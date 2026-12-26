//go:build am335x

package machine

import (
	"errors"
	"runtime/volatile"
	"unsafe"
)

var (
	errI2CLength         = errors.New("i2c: transfer length is not supported")
	errI2CArbitration    = errors.New("i2c: arbitration lost")
	errI2CControllerDead = errors.New("i2c: timeout on controller reset")
)

// U-Boot drivers/i2c/omap24xx_i2c.c, reg_map_ip_v2.
type i2cRegs struct {
	_         [0x10]byte
	SYSC      volatile.Register32 // 0x10
	_         [0x10]byte
	STATUSRAW volatile.Register32 // 0x24
	STATUS    volatile.Register32 // 0x28, write 1 to clear
	_         [0x64]byte
	SYSS      volatile.Register32 // 0x90
	BUF       volatile.Register32 // 0x94
	CNT       volatile.Register32 // 0x98
	DATA      volatile.Register32 // 0x9c
	_         uint32
	CON       volatile.Register32 // 0xa4
	OA        volatile.Register32 // 0xa8
	SA        volatile.Register32 // 0xac
	PSC       volatile.Register32 // 0xb0
	SCLL      volatile.Register32 // 0xb4
	SCLH      volatile.Register32 // 0xb8
}

const (
	i2cSTT = 1 << 0
	i2cSTP = 1 << 1
	i2cTRX = 1 << 9
	i2cMST = 1 << 10
	i2cEN  = 1 << 15

	i2cStatusAL   = 1 << 0
	i2cStatusNACK = 1 << 1
	i2cStatusARDY = 1 << 2
	i2cStatusRRDY = 1 << 3
	i2cStatusXRDY = 1 << 4
	i2cStatusBB   = 1 << 12

	i2cClock       = 48000000
	i2cSampleClock = 12000000

	i2cTimeout = 50_000_000 // ns, without progress on the bus
)

// I2C is one of the three I2C controllers.
type I2C struct {
	Bus       *i2cRegs
	clockCtrl uintptr
	sda, scl  Pin
	mux       uint8
}

// I2C0 connects to the power controller, the EEPROM and the HDMI encoder of
// the BeagleBone Black, and is not on its headers.
var (
	I2C0 = &I2C{(*i2cRegs)(unsafe.Pointer(uintptr(0x44e0b000))), 0x44e004b8, 96 + 5, 96 + 6, 0}
	I2C1 = &I2C{(*i2cRegs)(unsafe.Pointer(uintptr(0x4802a000))), 0x44e00048, 4, 5, 2}
	I2C2 = &I2C{(*i2cRegs)(unsafe.Pointer(uintptr(0x4819c000))), 0x44e00044, 12, 13, 3}
)

// I2CConfig is used to store config info for I2C.
type I2CConfig struct {
	Frequency uint32
	SCL       Pin
	SDA       Pin
}

// Configure resets the controller and connects its pins. The pins of each
// controller are fixed, so SCL and SDA can be zero.
func (i2c *I2C) Configure(config I2CConfig) error {
	if config.Frequency == 0 {
		config.Frequency = 100 * KHz
	}
	if config.SDA != 0 || config.SCL != 0 {
		if config.SDA != i2c.sda {
			return ErrInvalidDataPin
		}
		if config.SCL != i2c.scl {
			return ErrInvalidClockPin
		}
	}
	i2c.connectPins()
	enableModule(i2c.clockCtrl)
	i2c.Bus.CON.Set(0)
	i2c.Bus.SYSC.Set(2)
	i2c.Bus.CON.Set(i2cEN)
	end := nanotime() + i2cTimeout
	for !i2c.Bus.SYSS.HasBits(1) {
		if nanotime() > end {
			return errI2CControllerDead
		}
	}
	return i2c.SetBaudRate(config.Frequency)
}

func (i2c *I2C) connectPins() {
	mode := uint32(i2c.mux) | padPullUp | padInputEnable
	i2c.sda.pad().Set(mode)
	i2c.scl.pad().Set(mode)
}

// SetBaudRate sets the bus speed, from 25 kHz to 400 kHz.
func (i2c *I2C) SetBaudRate(br uint32) error {
	if br < 25*KHz || br > 400*KHz {
		return errInvalidI2CBaudrate
	}
	// The I2C specification needs a longer low time in fast mode, NXP UM10204.
	period := (i2cSampleClock + br - 1) / br
	low := period / 2
	if br > 100*KHz {
		low = period * 3 / 5
	}
	i2c.Bus.CON.Set(0)
	i2c.Bus.PSC.Set(i2cClock/i2cSampleClock - 1)
	i2c.Bus.SCLL.Set(low - 7)
	i2c.Bus.SCLH.Set(period - low - 5)
	i2c.Bus.CON.Set(i2cEN)
	return nil
}

// Tx writes w and then reads into r, with a repeated start between them. If
// both are empty, it checks that a device acknowledges the address.
func (i2c *I2C) Tx(addr uint16, w, r []byte) error {
	if len(w) > 0xffff || len(r) > 0xffff {
		return errI2CLength
	}
	if err := i2c.waitIdle(); err != nil {
		return err
	}
	if len(w)+len(r) == 0 {
		return i2c.probe(addr)
	}
	i2c.Bus.SA.Set(uint32(addr))
	if len(w) != 0 {
		con := uint32(i2cTRX)
		if len(r) == 0 {
			con |= i2cSTP
		}
		if err := i2c.transfer(con, w); err != nil {
			return err
		}
	}
	if len(r) != 0 {
		if err := i2c.transfer(i2cSTP, r); err != nil {
			return err
		}
	}
	return i2c.waitIdle()
}

// transfer sends a start and the address, and moves the data.
func (i2c *I2C) transfer(con uint32, data []byte) error {
	bus := i2c.Bus
	bus.STATUS.Set(0xffff)
	bus.CNT.Set(uint32(len(data)))
	bus.CON.Set(i2cEN | i2cMST | i2cSTT | con)

	end := nanotime() + i2cTimeout
	for {
		status := bus.STATUSRAW.Get()
		switch {
		case status&i2cStatusAL != 0:
			i2c.reset()
			return errI2CArbitration
		case status&i2cStatusNACK != 0:
			bus.CON.Set(i2cEN | i2cMST | i2cSTP | con)
			err := i2c.waitIdle()
			i2c.reset()
			if err != nil {
				return err
			}
			return errI2CAckExpected
		case status&i2cStatusRRDY != 0 && len(data) != 0:
			data[0] = byte(bus.DATA.Get())
			data = data[1:]
			bus.STATUS.Set(i2cStatusRRDY)
			end = nanotime() + i2cTimeout
		case status&i2cStatusXRDY != 0 && len(data) != 0:
			bus.DATA.Set(uint32(data[0]))
			data = data[1:]
			bus.STATUS.Set(i2cStatusXRDY)
			end = nanotime() + i2cTimeout
		case status&i2cStatusARDY != 0 && len(data) == 0:
			return nil
		case nanotime() > end:
			i2c.reset()
			if con&i2cTRX != 0 {
				return errI2CWriteTimeout
			}
			return errI2CReadTimeout
		}
	}
}

// probe sends the address with the pins as open drain GPIOs, because the
// controller cannot send an address without data.
func (i2c *I2C) probe(addr uint16) error {
	i2c.Bus.CON.Set(0)
	for _, p := range [...]Pin{i2c.scl, i2c.sda} {
		p.Configure(PinConfig{Mode: PinInputPullup})
		p.Low()
	}
	defer i2c.reset()
	defer i2c.connectPins()

	delay := func() {
		end := nanotime() + 5000
		for nanotime() < end {
		}
	}
	set := func(p Pin, high bool) {
		mask := uint32(1) << (p % 32)
		if high {
			p.bank().OE.SetBits(mask)
		} else {
			p.bank().OE.ClearBits(mask)
		}
		delay()
	}
	// A device can hold SCL low to stretch the clock.
	clockHigh := func() bool {
		set(i2c.scl, true)
		end := nanotime() + i2cTimeout
		for !i2c.scl.Get() {
			if nanotime() > end {
				set(i2c.sda, true)
				return false
			}
		}
		delay()
		return true
	}

	set(i2c.sda, false) // start
	nack := false
	for i := 8; i >= 0; i-- {
		set(i2c.scl, false)
		// The last bit is the acknowledge of the device.
		set(i2c.sda, i == 0 || addr<<2>>i&1 != 0)
		if !clockHigh() {
			return errI2CBusReadyTimeout
		}
		nack = i2c.sda.Get()
	}
	set(i2c.scl, false)
	set(i2c.sda, false)
	if !clockHigh() {
		return errI2CBusReadyTimeout
	}
	set(i2c.sda, true) // stop
	if nack {
		return errI2CAckExpected
	}
	return nil
}

// waitIdle waits until there is a stop on the bus.
func (i2c *I2C) waitIdle() error {
	end := nanotime() + i2cTimeout
	for i2c.Bus.STATUSRAW.HasBits(i2cStatusBB) {
		if nanotime() > end {
			i2c.reset()
			return errI2CBusReadyTimeout
		}
	}
	return nil
}

// reset stops the controller, and removes the rest of a failed transfer.
func (i2c *I2C) reset() {
	i2c.Bus.CON.Set(0)
	i2c.Bus.BUF.Set(1<<14 | 1<<6)
	i2c.Bus.STATUS.Set(0xffff)
	i2c.Bus.CON.Set(i2cEN)
}

//go:linkname nanotime runtime.nanotime
func nanotime() int64
