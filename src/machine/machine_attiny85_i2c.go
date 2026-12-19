//go:build attiny85

package machine

import "device/avr"

// I2C is the USI in two-wire mode, used as a controller.
// See the ATtiny25/45/85 datasheet section 15.3.4 and Microchip app note AVR310.
type I2C struct {
	delayCycles uint16
}

// I2C0 uses PB0 for SDA and PB2 for SCL.
var I2C0 = &I2C{}

// I2CConfig is used to store config info for I2C.
type I2CConfig struct {
	Frequency uint32
}

const (
	i2cSDA = 1 << 0
	i2cSCL = 1 << 2

	i2cUSICR = avr.USICR_USIWM1 | avr.USICR_USICS1 | avr.USICR_USICLK

	i2cUSISRFlags = avr.USISR_USISIF | avr.USISR_USIOIF | avr.USISR_USIPF | avr.USISR_USIDC
	i2cUSISR8Bit  = i2cUSISRFlags
	i2cUSISR1Bit  = i2cUSISRFlags | 0xe
)

// Configure sets up the USI for I2C. The bus needs external pull-up resistors.
func (i2c *I2C) Configure(config I2CConfig) error {
	if config.Frequency == 0 {
		config.Frequency = 100 * KHz
	}
	if err := i2c.SetBaudRate(config.Frequency); err != nil {
		return err
	}
	avr.PORTB.SetBits(i2cSDA | i2cSCL)
	avr.DDRB.SetBits(i2cSDA | i2cSCL)
	avr.USIDR.Set(0xff)
	avr.USICR.Set(i2cUSICR)
	avr.USISR.Set(i2cUSISRFlags)
	return nil
}

// SetBaudRate sets the SCL frequency. The bus can run slower than requested.
func (i2c *I2C) SetBaudRate(br uint32) error {
	if br == 0 || br > 400*KHz {
		return errInvalidI2CBaudrate
	}
	const (
		overheadCycles = 19
		loopCycles     = 7
	)
	halfCycles := CPUFrequency() / (2 * br)
	i2c.delayCycles = 0
	if halfCycles > overheadCycles {
		i2c.delayCycles = uint16((halfCycles - overheadCycles + loopCycles - 1) / loopCycles)
	}
	return nil
}

// Tx does a write and then a read, with a repeated start between them.
// With empty w and r it sends only the address, to probe for a device.
func (i2c *I2C) Tx(addr uint16, w, r []byte) error {
	err := i2c.tx(uint8(addr), w, r)
	i2c.stop()
	return err
}

func (i2c *I2C) tx(addr uint8, w, r []byte) error {
	if len(w) > 0 || len(r) == 0 {
		if err := i2c.start(); err != nil {
			return err
		}
		if !i2c.writeByte(addr << 1) {
			return errI2CAckExpected
		}
		for _, b := range w {
			if !i2c.writeByte(b) {
				return errI2CAckExpected
			}
		}
	}
	if len(r) > 0 {
		if err := i2c.start(); err != nil {
			return err
		}
		if !i2c.writeByte(addr<<1 | 1) {
			return errI2CAckExpected
		}
		for i := range r {
			r[i] = i2c.readByte(i == len(r)-1)
		}
	}
	return nil
}

func (i2c *I2C) delay() {
	for range i2c.delayCycles {
		avr.Asm("nop")
	}
}

// waitSCL waits for SCL to go high, because a target can hold it low.
func (i2c *I2C) waitSCL() bool {
	for range uint16(0xffff) {
		if avr.PINB.HasBits(i2cSCL) {
			return true
		}
	}
	return false
}

func (i2c *I2C) start() error {
	avr.PORTB.SetBits(i2cSDA | i2cSCL)
	if !i2c.waitSCL() {
		return errI2CSignalStartTimeout
	}
	i2c.delay()
	avr.PORTB.ClearBits(i2cSDA)
	i2c.delay()
	avr.PORTB.ClearBits(i2cSCL)
	avr.PORTB.SetBits(i2cSDA)
	return nil
}

func (i2c *I2C) stop() {
	avr.PORTB.ClearBits(i2cSDA)
	avr.PORTB.SetBits(i2cSCL)
	i2c.waitSCL()
	i2c.delay()
	avr.PORTB.SetBits(i2cSDA)
	i2c.delay()
}

// transfer clocks bits until the USI counter overflows and returns USIDR.
func (i2c *I2C) transfer(usisr uint8) uint8 {
	avr.USISR.Set(usisr)
	for {
		i2c.delay()
		avr.USICR.Set(i2cUSICR | avr.USICR_USITC)
		if !i2c.waitSCL() {
			break
		}
		i2c.delay()
		avr.USICR.Set(i2cUSICR | avr.USICR_USITC)
		if avr.USISR.HasBits(avr.USISR_USIOIF) {
			break
		}
	}
	i2c.delay()
	data := avr.USIDR.Get()
	avr.USIDR.Set(0xff)
	avr.DDRB.SetBits(i2cSDA)
	return data
}

// writeByte sends b and reports whether the target sent an ACK.
func (i2c *I2C) writeByte(b byte) bool {
	avr.PORTB.ClearBits(i2cSCL)
	avr.USIDR.Set(b)
	i2c.transfer(i2cUSISR8Bit)
	avr.DDRB.ClearBits(i2cSDA)
	return i2c.transfer(i2cUSISR1Bit)&1 == 0
}

// readByte reads one byte and sends a NACK after the last byte.
func (i2c *I2C) readByte(last bool) byte {
	avr.DDRB.ClearBits(i2cSDA)
	b := i2c.transfer(i2cUSISR8Bit)
	if last {
		avr.USIDR.Set(0xff)
	} else {
		avr.USIDR.Set(0)
	}
	i2c.transfer(i2cUSISR1Bit)
	return b
}
