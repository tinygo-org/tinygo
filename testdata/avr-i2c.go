package main

import (
	"device/avr"
	"machine"
)

func main() {
	err := machine.I2C0.Configure(machine.I2CConfig{Frequency: 100 * machine.KHz})
	if err != nil {
		println("configure:", err.Error())
		return
	}
	for i := 0; i < 2; i++ {
		if err := machine.I2C0.Tx(0x3d, []byte{0x5a}, nil); err != nil {
			println("tx:", err.Error())
			return
		}
		if avr.TWCR.HasBits(avr.TWCR_TWSTO) {
			println("stop still pending")
			return
		}
	}
	println("pass")
}
