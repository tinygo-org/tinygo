//go:build lpc18xx

package machine

import (
	"device/nxp"
	"errors"
	"runtime/volatile"
)

var (
	errI2CTimeout     = errors.New("i2c: timeout")
	errI2CInvalidRate = errors.New("i2c: invalid baud rate")
)

const i2cTimeout = 100_000

// The I2C base clocks run from the 12 MHz IRC.
const i2cClock = 12 * MHz

// I2CConfig is used to store config info for I2C.
type I2CConfig struct {
	Frequency uint32
	SCL       Pin
	SDA       Pin
}

// I2C is one of the I2C0 or I2C1 peripherals. The pads are fixed by the board, so SCL and SDA are ignored.
type I2C struct {
	Bus         *nxp.I2C_Type
	baseClock   *volatile.Register32
	branchClock *volatile.Register32
	scl, sda    pinPad
}

// I2C status codes, see UM10430 I2C master transmitter and receiver mode tables.
const (
	i2cStart      = 0x08
	i2cRepStart   = 0x10
	i2cAddrWAck   = 0x18
	i2cDataWAck   = 0x28
	i2cAddrRAck   = 0x40
	i2cDataRAck   = 0x50
	i2cDataRNack  = 0x58
	i2cArbitLost  = 0x38
	i2cConClrBits = nxp.I2C_CONCLR_AAC | nxp.I2C_CONCLR_SIC | nxp.I2C_CONCLR_STAC
)

// Configure enables the I2C peripheral as a controller.
func (i2c *I2C) Configure(config I2CConfig) error {
	if config.Frequency == 0 {
		config.Frequency = 100 * KHz
	}
	i2c.baseClock.Set(nxp.CGU_BASE_APB3_CLK_CLK_SEL_IRC_DEFAULT<<nxp.CGU_BASE_APB3_CLK_CLK_SEL_Pos | nxp.CGU_BASE_APB3_CLK_AUTOBLOCK)
	i2c.branchClock.SetBits(nxp.CCU1_CLK_APB3_I2C1_CFG_RUN)

	// Input buffer on, glitch filter off, fast slew, as the Tessel firmware MD_PLN_FAST.
	const padCfg = scuEPUN | scuEZI | scuEHS | scuZIF
	i2c.scl.sfs().Set(uint32(i2c.scl.fn) | padCfg)
	i2c.sda.sfs().Set(uint32(i2c.sda.fn) | padCfg)

	i2c.Bus.CONCLR.Set(i2cConClrBits | nxp.I2C_CONCLR_I2ENC)
	if err := i2c.SetBaudRate(config.Frequency); err != nil {
		return err
	}
	i2c.Bus.CONSET.Set(nxp.I2C_CONSET_I2EN)
	return nil
}

// SetBaudRate sets the SCL frequency. The result is never above br.
func (i2c *I2C) SetBaudRate(br uint32) error {
	if br == 0 {
		return errI2CInvalidRate
	}
	period := (i2cClock + br - 1) / br
	low := period / 2
	if br > 100*KHz {
		// Fast mode needs SCL low for at least 1.3 us, see the I2C specification UM10204 table 10.
		low = period * 2 / 3
	}
	high := period - low
	if low < 4 || high < 4 || low > 0xffff || high > 0xffff {
		return errI2CInvalidRate
	}
	i2c.Bus.SCLL.Set(low)
	i2c.Bus.SCLH.Set(high)
	return nil
}

// Tx does a write then a read transaction. With no data it sends only the address, to probe for a device.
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
		if err := i2c.send(addr<<1, i2cAddrWAck); err != nil {
			return err
		}
		for _, b := range w {
			if err := i2c.send(b, i2cDataWAck); err != nil {
				return err
			}
		}
	}
	if len(r) == 0 {
		return nil
	}
	if err := i2c.start(); err != nil {
		return err
	}
	if err := i2c.send(addr<<1|1, i2cAddrRAck); err != nil {
		return err
	}
	for i := range r {
		want := uint32(i2cDataRAck)
		if i == len(r)-1 {
			i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_AAC)
			want = i2cDataRNack
		} else {
			i2c.Bus.CONSET.Set(nxp.I2C_CONSET_AA)
		}
		i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_SIC)
		if err := i2c.wait(); err != nil {
			return err
		}
		if i2c.Bus.STAT.Get() != want {
			return errI2CBusError
		}
		r[i] = byte(i2c.Bus.DAT.Get())
	}
	return nil
}

func (i2c *I2C) start() error {
	// SI is set only for a repeated start. Clear it after STA, see UM10430 I2C master transmitter mode.
	repeated := i2c.Bus.CONSET.HasBits(nxp.I2C_CONSET_SI)
	i2c.Bus.CONSET.Set(nxp.I2C_CONSET_STA)
	if repeated {
		i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_SIC)
	}
	if err := i2c.wait(); err != nil {
		return err
	}
	i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_STAC)
	if s := i2c.Bus.STAT.Get(); s != i2cStart && s != i2cRepStart {
		return errI2CBusError
	}
	return nil
}

func (i2c *I2C) send(b byte, ack uint32) error {
	i2c.Bus.DAT.Set(uint32(b))
	i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_SIC)
	if err := i2c.wait(); err != nil {
		return err
	}
	switch i2c.Bus.STAT.Get() {
	case ack:
		return nil
	case i2cArbitLost:
		return errI2CBusError
	default:
		return errI2CAckExpected
	}
}

func (i2c *I2C) stop() {
	i2c.Bus.CONSET.Set(nxp.I2C_CONSET_STO)
	i2c.Bus.CONCLR.Set(nxp.I2C_CONCLR_SIC | nxp.I2C_CONCLR_AAC)
	for i := 0; i < i2cTimeout && i2c.Bus.CONSET.HasBits(nxp.I2C_CONSET_STO); i++ {
	}
}

func (i2c *I2C) wait() error {
	for i := 0; i < i2cTimeout; i++ {
		if i2c.Bus.CONSET.HasBits(nxp.I2C_CONSET_SI) {
			return nil
		}
	}
	return errI2CTimeout
}
