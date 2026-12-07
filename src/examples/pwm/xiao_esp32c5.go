//go:build xiao_esp32c5

package main

import "machine"

var (
	pwm  = machine.PWM0
	pinA = machine.D0
	pinB = machine.D2
)
