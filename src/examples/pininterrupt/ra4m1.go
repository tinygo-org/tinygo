//go:build ra4m1

package main

import "machine"

const (
	button          = machine.D2
	buttonMode      = machine.PinInputPullup
	buttonPinChange = machine.PinFalling
)
