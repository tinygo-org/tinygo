//go:build avr && (atmega || atmega32u4)

package machine

import (
	"device/avr"
	"runtime/volatile"
)

// I2C on AVR.
type I2C struct {
	srReg *volatile.Register8
	brReg *volatile.Register8
	crReg *volatile.Register8
	drReg *volatile.Register8

	srPS0 byte
	srPS1 byte
	crEN  byte
	crINT byte
	crSTO byte
	crEA  byte
	crSTA byte

	sda Pin
	scl Pin
}

// I2C0 is the TWI peripheral. The atmega328pb also has I2C1.
var I2C0 = &I2C{
	srReg: avr.TWSR,
	brReg: avr.TWBR,
	crReg: avr.TWCR,
	drReg: avr.TWDR,
	srPS0: avr.TWSR_TWPS0,
	srPS1: avr.TWSR_TWPS1,
	crEN:  avr.TWCR_TWEN,
	crINT: avr.TWCR_TWINT,
	crSTO: avr.TWCR_TWSTO,
	crEA:  avr.TWCR_TWEA,
	crSTA: avr.TWCR_TWSTA,
	sda:   twi0SDA,
	scl:   twi0SCL,
}

// I2CConfig is used to store config info for I2C.
type I2CConfig struct {
	Frequency uint32
}

// Configure is intended to setup the I2C interface.
func (i2c *I2C) Configure(config I2CConfig) error {
	// Default I2C bus speed is 100 kHz.
	if config.Frequency == 0 {
		config.Frequency = 100 * KHz
	}

	// Activate internal pullups for twi.
	i2c.sda.Configure(PinConfig{Mode: PinInputPullup})
	i2c.scl.Configure(PinConfig{Mode: PinInputPullup})

	return i2c.SetBaudRate(config.Frequency)
}

// SetBaudRate sets the communication speed for I2C.
func (i2c *I2C) SetBaudRate(br uint32) error {
	// Initialize twi prescaler and bit rate.
	i2c.srReg.ClearBits(i2c.srPS0 | i2c.srPS1)

	// twi bit rate formula from atmega128 manual pg. 204:
	// SCL Frequency = CPU Clock Frequency / (16 + (2 * TWBR))
	// NOTE: TWBR should be 10 or higher for controller mode.
	// It is 72 for a 16mhz board with 100kHz TWI
	i2c.brReg.Set(uint8(((CPUFrequency() / br) - 16) / 2))

	// Enable twi module.
	i2c.crReg.Set(i2c.crEN)

	return nil
}

const (
	i2cStatusWriteAddressNACK = 0x20
	i2cStatusDataNACK         = 0x30
	i2cStatusReadAddressNACK  = 0x48
)

// Tx does a single I2C transaction at the specified address.
// It clocks out the given address, writes the bytes in w, reads back len(r)
// bytes and stores them in r, and generates a stop condition on the bus.
// If w and r are both empty, it only sends the address to probe for an ACK.
func (i2c *I2C) Tx(addr uint16, w, r []byte) error {
	if len(w) != 0 || len(r) == 0 {
		if err := i2c.start(uint8(addr), true); err != nil { // start transmission for writing
			i2c.stop()
			return err
		}
		for _, b := range w {
			if err := i2c.writeByte(b); err != nil {
				i2c.stop()
				return err
			}
		}
	}
	if len(r) != 0 {
		if err := i2c.start(uint8(addr), false); err != nil { // re-start transmission for reading
			i2c.stop()
			return err
		}
		for i := range r { // read each char
			r[i] = i2c.readByte(i < len(r)-1)
		}
	}
	i2c.stop()
	return nil
}

// start starts an I2C communication session.
func (i2c *I2C) start(address uint8, write bool) error {
	// Clear TWI interrupt flag, put start condition on SDA, and enable TWI.
	i2c.crReg.Set((i2c.crINT | i2c.crSTA | i2c.crEN))

	// Wait till start condition is transmitted.
	for !i2c.crReg.HasBits(i2c.crINT) {
	}

	// Write 7-bit shifted peripheral address.
	address <<= 1
	if !write {
		address |= 1 // set read flag
	}
	if err := i2c.writeByte(address); err != nil {
		return err
	}

	status := i2c.status()
	if write && status == i2cStatusWriteAddressNACK || !write && status == i2cStatusReadAddressNACK {
		return errI2CAckExpected
	}
	return nil
}

func (i2c *I2C) status() uint8 {
	return i2c.srReg.Get() &^ (i2c.srPS0 | i2c.srPS1)
}

// stop ends an I2C communication session.
func (i2c *I2C) stop() {
	// Send stop condition.
	i2c.crReg.Set(i2c.crEN | i2c.crINT | i2c.crSTO)

	// Wait for stop condition to be executed on bus.
	for i2c.crReg.HasBits(i2c.crSTO) {
	}
}

// writeByte writes a single byte to the I2C bus.
func (i2c *I2C) writeByte(data byte) error {
	// Write data to register.
	i2c.drReg.Set(data)

	// Clear TWI interrupt flag and enable TWI.
	i2c.crReg.Set(i2c.crEN | i2c.crINT)

	// Wait till data is transmitted.
	for !i2c.crReg.HasBits(i2c.crINT) {
	}
	if i2c.status() == i2cStatusDataNACK {
		return errI2CAckExpected
	}
	return nil
}

// readByte reads a single byte from the I2C bus.
// Per I2C spec UM10204 section 3.1.6, the last byte must be NACKed.
func (i2c *I2C) readByte(ack bool) byte {
	// Clear TWI interrupt flag and enable TWI.
	cr := i2c.crEN | i2c.crINT
	if ack {
		cr |= i2c.crEA
	}
	i2c.crReg.Set(cr)

	// Wait till read request is transmitted.
	for !i2c.crReg.HasBits(i2c.crINT) {
	}

	return byte(i2c.drReg.Get())
}
