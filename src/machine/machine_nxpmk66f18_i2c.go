//go:build nxp && mk66f18

package machine

import "device/nxp"

const (
	i2cMuxPos     = nxp.PORT_PCR0_MUX_Pos
	i2cPinControl = nxp.PORT_PCR0_ODE | nxp.PORT_PCR0_SRE | nxp.PORT_PCR0_DSE
)

var (
	I2C0 = &_I2C0
	I2C1 = &_I2C1
	I2C2 = &_I2C2
	I2C3 = &_I2C3

	_I2C0 = I2C{Bus: nxp.I2C0, SCGC: &nxp.SIM.SCGC4, SCGCMask: nxp.SIM_SCGC4_I2C0, SDA: I2C0_SDA_PIN, SCL: I2C0_SCL_PIN, mux: 2}
	_I2C1 = I2C{Bus: nxp.I2C1, SCGC: &nxp.SIM.SCGC4, SCGCMask: nxp.SIM_SCGC4_I2C1, SDA: I2C1_SDA_PIN, SCL: I2C1_SCL_PIN, mux: 2}
	_I2C2 = I2C{Bus: nxp.I2C2, SCGC: &nxp.SIM.SCGC1, SCGCMask: nxp.SIM_SCGC1_I2C2, SDA: I2C2_SDA_PIN, SCL: I2C2_SCL_PIN, mux: 5}
	_I2C3 = I2C{Bus: nxp.I2C3, SCGC: &nxp.SIM.SCGC1, SCGCMask: nxp.SIM_SCGC1_I2C3, SDA: I2C3_SDA_PIN, SCL: I2C3_SCL_PIN, mux: 2}
)
