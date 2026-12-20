//go:build esp32

package main

import "machine"

const (
	pinSCK = machine.GPIO26
	pinWS  = machine.GPIO25
	pinSDO = machine.GPIO22
)
