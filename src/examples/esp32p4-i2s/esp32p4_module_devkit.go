//go:build esp32p4_module_devkit

package main

import "machine"

var i2s = &machine.I2S0

const (
	pinSCK = machine.I2S_BCLK
	pinWS  = machine.I2S_LRCLK
	pinSDO = machine.I2S_SDATA
	mclk   = machine.I2S_MCLK
)

func boardEnableAmplifier(enable bool) {
	machine.SetAmplifier(machine.AMP_EN, machine.AMP_EN_ACTIVE_HIGH, enable)
}
