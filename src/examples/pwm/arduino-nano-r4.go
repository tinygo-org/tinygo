//go:build arduino_nano_r4

package main

import "machine"

var (
	pwm  = machine.PWM4
	pinA = machine.D1
	pinB = machine.LED
)
