//go:build arduino_uno_r4_wifi

package main

import "machine"

var (
	pwm  = machine.PWM1
	pinA = machine.D3
	pinB = machine.D2
)
