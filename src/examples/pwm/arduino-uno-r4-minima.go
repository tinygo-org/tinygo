//go:build arduino_uno_r4_minima

package main

import "machine"

var (
	pwm  = machine.PWM3
	pinA = machine.D13
	pinB = machine.D10
)
