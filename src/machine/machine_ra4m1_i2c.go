//go:build ra4m1

package machine

import (
	"device/arm"
	"device/renesas"
	"unsafe"
)

// IIC modules run from PCLKB, set to 24 MHz in runtime_ra4m1.go.
const i2cClockFrequency = 24_000_000

// PSEL value for the IIC pin function (R01UH0887 tables 19.6 to 19.13).
const pselIIC uint32 = 0x07

// ICCR1 lower bits with SOWP=1, SCLO=1, SDAO=1 so reset writes do not drive
// SCL or SDA low. See FSP r_iic_master.c IIC_MASTER_PRV_SCL_SDA_NOT_DRIVEN.
const iicNotDriven uint8 = 0x1F

// Upper three reserved bits of ICBRL and ICBRH must be written as 1.
// See FSP r_iic_master.c IIC_MASTER_BUS_RATE_REG_RESERVED_BITS.
const iicBitRateReserved uint8 = 0xE0

// Spin count for IIC status waits, giving at least 10 ms at 48 MHz.
const i2cTimeout = 100_000

// I2CConfig is used to configure the I2C bus.
type I2CConfig struct {
	Frequency uint32
	SDA       Pin
	SCL       Pin
}

// I2C is an RIIC peripheral in controller mode.
type I2C struct {
	Bus      *renesas.IIC1_Type
	mstpMask uint32
	index    uint8
	sdaPin   Pin
	sclPin   Pin
	sda      Pin
	scl      Pin
	freq     uint32
}

var (
	iic0 = I2C{
		Bus:      (*renesas.IIC1_Type)(unsafe.Pointer(renesas.IIC0)),
		mstpMask: renesas.MSTP_MSTPCRB_MSTPB9_Msk,
		index:    0,
	}
	iic1 = I2C{
		Bus:      renesas.IIC1,
		mstpMask: renesas.MSTP_MSTPCRB_MSTPB8_Msk,
		index:    1,
	}
)

// i2cSCLPin and i2cSDAPin report whether p can carry that signal for the given
// IIC module. See ArduinoCore-renesas 1.6.0 variants/UNOWIFIR4/pinmux.inc.
func i2cSCLPin(index uint8, p Pin) bool {
	switch index {
	case 0:
		return p == P4_00 || p == P4_08 || p == P2_04
	case 1:
		return p == P1_00 || p == P2_05
	}
	return false
}

func i2cSDAPin(index uint8, p Pin) bool {
	switch index {
	case 0:
		return p == P4_01 || p == P4_07
	case 1:
		return p == P1_01 || p == P2_06
	}
	return false
}

// Configure sets up the I2C peripheral in controller mode.
func (i2c *I2C) Configure(config I2CConfig) error {
	if config.SDA == 0 {
		config.SDA = i2c.sdaPin
	}
	if config.SCL == 0 {
		config.SCL = i2c.sclPin
	}
	if config.Frequency == 0 {
		config.Frequency = 100_000
	}

	if config.SDA == NoPin || !i2cSDAPin(i2c.index, config.SDA) {
		return ErrInvalidDataPin
	}
	if config.SCL == NoPin || !i2cSCLPin(i2c.index, config.SCL) {
		return ErrInvalidClockPin
	}

	cks, brl, brh, err := i2cBitRate(config.Frequency)
	if err != nil {
		return err
	}

	if err := i2cReleaseStuckBus(config.SDA, config.SCL); err != nil {
		return err
	}

	i2c.sda = config.SDA
	i2c.scl = config.SCL
	i2c.freq = config.Frequency

	i2c.configurePins()
	i2c.initBus(cks, brl, brh)
	return nil
}

// configurePins switches SDA and SCL to the IIC peripheral function with
// pull-up and middle drive, leaving NCODR at 0 as Arduino Wire.cpp does.
func (i2c *I2C) configurePins() {
	extra := uint32(renesas.PFS_P000PFS_PCR_Msk | renesas.PFS_P000PFS_DSCR_Msk)
	configurePeripheralPin(i2c.sda, pselIIC, extra)
	configurePeripheralPin(i2c.scl, pselIIC, extra)
}

// initBus resets and initializes the IIC peripheral (R01UH0887 section 29.3.2
// and FSP r_iic_master.c iic_master_open_hw_master).
func (i2c *I2C) initBus(cks, brl, brh uint8) {
	renesas.MSTP.MSTPCRB.ClearBits(i2c.mstpMask)
	bus := i2c.Bus

	bus.ICCR1.Set(iicNotDriven)
	bus.ICCR1.Set(renesas.IIC0_ICCR1_IICRST_Msk | iicNotDriven)
	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | renesas.IIC0_ICCR1_IICRST_Msk | iicNotDriven)

	bus.ICSER.Set(0)
	bus.ICMR2.Set(0)
	bus.ICMR3.Set(renesas.IIC0_ICMR3_ACKWP_Msk)
	bus.ICFER.Set(renesas.IIC0_ICFER_SCLE_Msk |
		renesas.IIC0_ICFER_NFE_Msk |
		renesas.IIC0_ICFER_NACKE_Msk |
		renesas.IIC0_ICFER_MALE_Msk)
	bus.ICIER.Set(0)

	bus.ICMR1.Set(renesas.IIC0_ICMR1_BCWP_Msk | cks<<renesas.IIC0_ICMR1_CKS_Pos)
	bus.ICBRL.Set(iicBitRateReserved | brl)
	bus.ICBRH.Set(iicBitRateReserved | brh)

	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | iicNotDriven)
}

// i2cReleaseStuckBus clocks SCL up to 9 times if SDA is held low, then sends
// a STOP condition so a target left mid-transfer releases the bus.
func i2cReleaseStuckBus(sda, scl Pin) error {
	sda.Configure(PinConfig{Mode: PinInputPullup})
	scl.Configure(PinConfig{Mode: PinInputPullup})
	i2cBitDelay()

	if sda.Get() {
		return nil
	}

	for i := 0; i < 9; i++ {
		scl.Low()
		scl.Configure(PinConfig{Mode: PinOutput})
		i2cBitDelay()
		scl.Configure(PinConfig{Mode: PinInputPullup})
		i2cBitDelay()
		if sda.Get() {
			break
		}
	}

	if !sda.Get() {
		return errI2CBusError
	}

	// Send a STOP condition (SDA rising while SCL is high).
	sda.Low()
	sda.Configure(PinConfig{Mode: PinOutput})
	i2cBitDelay()
	sda.Configure(PinConfig{Mode: PinInputPullup})
	i2cBitDelay()
	return nil
}

func i2cBitDelay() {
	for i := 0; i < 100; i++ {
		arm.Asm("nop")
	}
}

// i2cBitRate returns CKS, ICBRL and ICBRH for the requested frequency in Hz.
// Presets match ArduinoCore-renesas 1.6.0 libraries/Wire/Wire.cpp; other rates
// use the R01UH0887 section 29.2.16 formulas with SCLE=1, NFE=1, NF=0 (1 stage).
func i2cBitRate(br uint32) (cks, brl, brh uint8, err error) {
	switch br {
	case 100_000:
		return 2, 27, 26, nil
	case 400_000:
		return 0, 16, 15, nil
	}
	if br == 0 || br > 400_000 {
		return 0, 0, 0, errInvalidI2CBaudrate
	}

	for c := uint8(0); c <= 7; c++ {
		iicPhi := uint64(i2cClockFrequency) >> c
		overhead := uint64(6)
		if c == 0 {
			overhead = 8
		}
		total := (iicPhi + uint64(br) - 1) / uint64(br)
		// With NFE=1 and NF=0 (1 stage), BRH and BRL must each be at least 2
		// (R01UH0887 section 29.2.16).
		if total < overhead+4 {
			continue
		}
		sum := total - overhead
		if sum <= 62 {
			h := sum / 2
			l := sum - h
			return c, uint8(l), uint8(h), nil
		}
	}
	return 0, 0, 0, errInvalidI2CBaudrate
}

// SetBaudRate updates the I2C clock frequency.
func (i2c *I2C) SetBaudRate(br uint32) error {
	cks, brl, brh, err := i2cBitRate(br)
	if err != nil {
		return err
	}
	if i2c.freq == 0 {
		return errI2CBusError
	}

	bus := i2c.Bus
	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | renesas.IIC0_ICCR1_IICRST_Msk | iicNotDriven)
	bus.ICMR1.Set(renesas.IIC0_ICMR1_BCWP_Msk | cks<<renesas.IIC0_ICMR1_CKS_Pos)
	bus.ICBRL.Set(iicBitRateReserved | brl)
	bus.ICBRH.Set(iicBitRateReserved | brh)
	bus.ICMR3.Set(renesas.IIC0_ICMR3_ACKWP_Msk)
	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | iicNotDriven)
	i2c.freq = br
	return nil
}

// Tx performs a write and/or read transaction with a 7-bit target address.
func (i2c *I2C) Tx(addr uint16, w, r []byte) error {
	if addr > 0x7F {
		return errI2CNotImplemented
	}
	if i2c.freq == 0 {
		return errI2CBusError
	}

	bus := i2c.Bus

	// Wait for bus free.
	if !i2c.waitBusFree() {
		i2c.recoverBus()
		return errI2CBusReadyTimeout
	}

	bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_NACKF_Msk |
		renesas.IIC0_ICSR2_STOP_Msk |
		renesas.IIC0_ICSR2_START_Msk |
		renesas.IIC0_ICSR2_AL_Msk)

	didWrite := len(w) > 0 || len(r) == 0
	if didWrite {
		bus.ICCR2.SetBits(renesas.IIC0_ICCR2_ST_Msk)
		if err := i2c.waitFlag(renesas.IIC0_ICSR2_TDRE_Msk, errI2CSignalStartTimeout); err != nil {
			return i2c.handleError(err, false)
		}

		bus.ICDRT.Set(byte(addr) << 1)
		for _, b := range w {
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_TDRE_Msk, errI2CWriteTimeout); err != nil {
				return i2c.handleError(err, false)
			}
			bus.ICDRT.Set(b)
		}

		if err := i2c.waitFlag(renesas.IIC0_ICSR2_TEND_Msk, errI2CWriteTimeout); err != nil {
			return i2c.handleError(err, false)
		}
	}

	stopIssued := false
	if len(r) > 0 {
		// Keep ACKWP set so later ACKBT writes take effect (R01UH0887 section 29.2.5 note 1).
		bus.ICMR3.Set(renesas.IIC0_ICMR3_ACKWP_Msk)

		if didWrite {
			bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_START_Msk)
			bus.ICCR2.SetBits(renesas.IIC0_ICCR2_RS_Msk)
			if err := i2c.waitRestart(); err != nil {
				return i2c.handleError(err, false)
			}
		} else {
			bus.ICCR2.SetBits(renesas.IIC0_ICCR2_ST_Msk)
		}

		if err := i2c.waitFlag(renesas.IIC0_ICSR2_TDRE_Msk, errI2CSignalStartTimeout); err != nil {
			return i2c.handleError(err, false)
		}

		bus.ICDRT.Set((byte(addr) << 1) | 1)
		if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
			return i2c.handleError(err, true)
		}

		// Master receive sequence from R01UH0887 figures 29.10 and 29.11 and
		// FSP r_iic_master.c iic_master_rxi_read_data.
		switch len(r) {
		case 1:
			bus.ICMR3.SetBits(renesas.IIC0_ICMR3_WAIT_Msk)
			bus.ICMR3.SetBits(renesas.IIC0_ICMR3_ACKBT_Msk)
			bus.ICDRR.Get()
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
				return i2c.handleError(err, true)
			}
			bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_STOP_Msk)
			bus.ICCR2.SetBits(renesas.IIC0_ICCR2_SP_Msk)
			r[0] = bus.ICDRR.Get()
			bus.ICMR3.ClearBits(renesas.IIC0_ICMR3_WAIT_Msk)
			stopIssued = true

		case 2:
			bus.ICMR3.SetBits(renesas.IIC0_ICMR3_WAIT_Msk)
			bus.ICDRR.Get()
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
				return i2c.handleError(err, true)
			}
			bus.ICMR3.SetBits(renesas.IIC0_ICMR3_ACKBT_Msk)
			r[0] = bus.ICDRR.Get()
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
				return i2c.handleError(err, true)
			}
			bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_STOP_Msk)
			bus.ICCR2.SetBits(renesas.IIC0_ICCR2_SP_Msk)
			r[1] = bus.ICDRR.Get()
			bus.ICMR3.ClearBits(renesas.IIC0_ICMR3_WAIT_Msk)
			stopIssued = true

		default:
			bus.ICDRR.Get()
			for i := 0; i < len(r)-2; i++ {
				if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
					return i2c.handleError(err, true)
				}
				if i == len(r)-3 {
					bus.ICMR3.SetBits(renesas.IIC0_ICMR3_WAIT_Msk)
				}
				r[i] = bus.ICDRR.Get()
			}
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
				return i2c.handleError(err, true)
			}
			bus.ICMR3.SetBits(renesas.IIC0_ICMR3_ACKBT_Msk)
			r[len(r)-2] = bus.ICDRR.Get()
			if err := i2c.waitFlag(renesas.IIC0_ICSR2_RDRF_Msk, errI2CReadTimeout); err != nil {
				return i2c.handleError(err, true)
			}
			bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_STOP_Msk)
			bus.ICCR2.SetBits(renesas.IIC0_ICCR2_SP_Msk)
			r[len(r)-1] = bus.ICDRR.Get()
			bus.ICMR3.ClearBits(renesas.IIC0_ICMR3_WAIT_Msk)
			stopIssued = true
		}
	}

	if !stopIssued {
		bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_STOP_Msk)
		bus.ICCR2.SetBits(renesas.IIC0_ICCR2_SP_Msk)
	}

	if !i2c.waitStop() {
		i2c.recoverBus()
		return errI2CSignalStopTimeout
	}

	bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_NACKF_Msk | renesas.IIC0_ICSR2_STOP_Msk)
	return nil
}

func (i2c *I2C) waitBusFree() bool {
	bus := i2c.Bus
	for i := 0; i < i2cTimeout; i++ {
		if !bus.ICCR2.HasBits(renesas.IIC0_ICCR2_BBSY_Msk) {
			return true
		}
	}
	return false
}

func (i2c *I2C) waitFlag(flag uint8, timeoutErr error) error {
	bus := i2c.Bus
	for i := 0; i < i2cTimeout; i++ {
		sr := bus.ICSR2.Get()
		if sr&renesas.IIC0_ICSR2_AL_Msk != 0 {
			return errI2CBusError
		}
		if sr&renesas.IIC0_ICSR2_NACKF_Msk != 0 {
			return errI2CAckExpected
		}
		if sr&flag != 0 {
			return nil
		}
	}
	return timeoutErr
}

func (i2c *I2C) waitRestart() error {
	bus := i2c.Bus
	for i := 0; i < i2cTimeout; i++ {
		sr := bus.ICSR2.Get()
		if sr&renesas.IIC0_ICSR2_AL_Msk != 0 {
			return errI2CBusError
		}
		if sr&renesas.IIC0_ICSR2_START_Msk != 0 && !bus.ICCR2.HasBits(renesas.IIC0_ICCR2_RS_Msk) {
			return nil
		}
	}
	return errI2CSignalStartTimeout
}

func (i2c *I2C) waitStop() bool {
	bus := i2c.Bus
	for i := 0; i < i2cTimeout; i++ {
		if bus.ICSR2.HasBits(renesas.IIC0_ICSR2_STOP_Msk) {
			return true
		}
	}
	return false
}

func (i2c *I2C) handleError(err error, inRead bool) error {
	bus := i2c.Bus
	if err == errI2CAckExpected && bus.ICCR2.HasBits(renesas.IIC0_ICCR2_MST_Msk) {
		bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_STOP_Msk)
		bus.ICCR2.SetBits(renesas.IIC0_ICCR2_SP_Msk)
		if inRead {
			bus.ICDRR.Get()
		}
		if i2c.waitStop() {
			bus.ICSR2.ClearBits(renesas.IIC0_ICSR2_NACKF_Msk | renesas.IIC0_ICSR2_STOP_Msk)
			return err
		}
	}
	i2c.recoverBus()
	return err
}

func (i2c *I2C) recoverBus() {
	if i2c.freq == 0 {
		return
	}
	bus := i2c.Bus
	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | renesas.IIC0_ICCR1_IICRST_Msk | iicNotDriven)
	bus.ICCR1.Set(renesas.IIC0_ICCR1_ICE_Msk | iicNotDriven)
	if !bus.ICCR1.HasBits(renesas.IIC0_ICCR1_SDAI_Msk) {
		_ = i2cReleaseStuckBus(i2c.sda, i2c.scl)
		i2c.configurePins()
		if cks, brl, brh, err := i2cBitRate(i2c.freq); err == nil {
			i2c.initBus(cks, brl, brh)
		}
	}
}
