//go:build nxp && mk20d7

package machine

import "device/nxp"

const (
	i2cMuxPos     = nxp.PORT_PCR_MUX_Pos
	i2cPinControl = nxp.PORT_PCR_ODE | nxp.PORT_PCR_SRE | nxp.PORT_PCR_DSE
)

var (
	I2C0 = &_I2C0
	I2C1 = &_I2C1

	_I2C0 = I2C{Bus: nxp.I2C0, SCGC: &nxp.SIM.SCGC4, SCGCMask: nxp.SIM_SCGC4_I2C0, SDA: I2C0_SDA_PIN, SCL: I2C0_SCL_PIN, mux: 2}
	_I2C1 = I2C{Bus: nxp.I2C1, SCGC: &nxp.SIM.SCGC4, SCGCMask: nxp.SIM_SCGC4_I2C1, SDA: I2C1_SDA_PIN, SCL: I2C1_SCL_PIN, mux: 2}
)
