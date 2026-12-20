//go:build esp32 || esp32c3 || esp32c5 || esp32c6 || esp32s3

package rmt

import (
	"device/esp"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// Channel is an RMT transmit channel. Each channel owns one block of RMT RAM
// and refills it half at a time from the interrupt handler.
type Channel struct {
	ch         uint8
	configured bool
	carrier    bool

	symbols   []Symbol
	bits      []byte
	zero, one Symbol
	pos       int

	off  int
	end  int
	eof  bool
	late bool
	err  error
	done volatile.Register8
}

const defaultResolution = 10_000_000

var enabled bool

// Configure sets up the channel and routes it to the pin.
func (c *Channel) Configure(config Config) error {
	if config.Resolution == 0 {
		config.Resolution = defaultResolution
	}
	div := (clockFreq + config.Resolution/2) / config.Resolution
	if div < 1 || div > 256 {
		return ErrInvalidResolution
	}

	var carrier uint32
	if config.CarrierFrequency != 0 {
		duty := uint32(config.CarrierDuty)
		if duty == 0 {
			duty = 50
		}
		total := clockFreq / config.CarrierFrequency
		high := total * duty / 100
		low := total - high
		if duty >= 100 || high < 1 || low < 1 || high > 0xffff || low > 0xffff {
			return ErrInvalidCarrier
		}
		carrier = high<<esp.RMT_CHCARRIER_DUTY_CARRIER_HIGH_Pos | low
	}

	if !enabled {
		enable()
		enabled = true
	}

	// DIV_CNT 0 divides by 256 (IDF rmt_ll_tx_set_channel_clock_div).
	c.setup(div&0xff, config.IdleLevel, carrier)

	config.Pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	esp.GPIO.FUNC_OUT_SEL_CFG[config.Pin].Set(signalOut[c.ch])
	c.carrier = carrier != 0
	c.configured = true
	return nil
}

// Write sends the symbols and waits until the last one is out.
func (c *Channel) Write(symbols []Symbol) error {
	c.symbols, c.bits = symbols, nil
	return c.transmit(len(symbols))
}

// WriteBits sends each bit of b as zero or one, most significant bit first.
func (c *Channel) WriteBits(b []byte, zero, one Symbol) error {
	c.symbols, c.bits = nil, b
	c.zero, c.one = zero, one
	return c.transmit(len(b))
}

func (c *Channel) transmit(n int) error {
	if !c.configured {
		return ErrNotConfigured
	}
	if n == 0 {
		return nil
	}
	c.resetMem()

	// Fill the whole block, then refill one half per threshold event
	// (IDF esp_driver_rmt/src/rmt_tx.c rmt_tx_do_transaction).
	c.pos, c.off, c.end = 0, 0, memWords
	c.eof, c.late, c.err = false, false, nil
	c.done.Set(0)
	c.fill()

	ena := intDone(c.ch) | intErr(c.ch)
	if !c.eof {
		ena |= intThr(c.ch)
	}
	mask := interrupt.Disable()
	esp.RMT.INT_CLR.Set(ena | intThr(c.ch))
	esp.RMT.INT_ENA.SetBits(ena)
	interrupt.Restore(mask)

	c.start()
	for c.done.Get() == 0 {
		gosched()
	}
	c.symbols, c.bits = nil, nil
	return c.err
}

//go:linkname gosched runtime.Gosched
func gosched()

func (c *Channel) mem() *[memWords]volatile.Register32 {
	return (*[memWords]volatile.Register32)(unsafe.Pointer(memBase + uintptr(c.ch)*memWords*4))
}

func (c *Channel) next() (Symbol, bool) {
	if c.bits != nil {
		if c.pos >= len(c.bits)*8 {
			return 0, false
		}
		bit := c.bits[c.pos>>3] << (c.pos & 7) & 0x80
		c.pos++
		if bit != 0 {
			return c.one, true
		}
		return c.zero, true
	}
	if c.pos >= len(c.symbols) {
		return 0, false
	}
	s := c.symbols[c.pos]
	c.pos++
	return s, true
}

// fill writes symbols up to c.end, then the end marker once the data runs out.
func (c *Channel) fill() {
	if c.eof {
		return
	}
	mem := c.mem()
	for c.off < c.end {
		s, ok := c.next()
		if !ok {
			mem[c.off].Set(0)
			c.off++
			c.eof = true
			break
		}
		mem[c.off].Set(uint32(s))
		c.off++
	}
	if c.off == memWords {
		c.off = 0
	}
}

func (c *Channel) finish(err error) {
	if err != nil {
		c.abort()
	}
	if c.carrier {
		c.carrierOff()
	}
	esp.RMT.INT_ENA.ClearBits(intDone(c.ch) | intErr(c.ch) | intThr(c.ch))
	if err == nil && c.late {
		err = ErrUnderrun
	}
	c.err = err
	c.done.Set(1)
}

// refill fills the half the hardware is not reading. If the interrupt came
// late, the hardware already reads stale words and the next half follows them.
func (c *Channel) refill() {
	// A threshold event before this read is covered by it, so drop it.
	esp.RMT.INT_CLR.Set(intThr(c.ch))
	rd := c.readAddr() % memWords
	start := 0
	if rd < memWords/2 {
		start = memWords / 2
	}
	if start != c.off {
		c.late = true
	}
	c.off, c.end = start, start+memWords/2
	c.fill()
}

// The RISC-V chips use an edge-triggered CPU interrupt, so loop until no
// event is left or a late one is lost.
func handleInterrupt() {
	for {
		st := esp.RMT.INT_ST.Get()
		if st == 0 {
			return
		}
		esp.RMT.INT_CLR.Set(st)
		for _, c := range channels {
			if st&intThr(c.ch) != 0 {
				c.refill()
				if c.eof {
					esp.RMT.INT_ENA.ClearBits(intThr(c.ch))
				}
			}
			if st&intErr(c.ch) != 0 {
				c.finish(ErrTransmit)
			} else if st&intDone(c.ch) != 0 {
				c.finish(nil)
			}
		}
	}
}

// enable turns on the RMT block (IDF hal/rmt_hal.c rmt_hal_init).
func enable() {
	enableClock()
	initGroup()
	esp.RMT.INT_ENA.Set(0)
	esp.RMT.INT_CLR.Set(0xffffffff)
	enableInterrupt()
}
