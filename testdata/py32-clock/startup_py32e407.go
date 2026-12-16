//go:build py32e407xx

package main

import "machine"

func init() {
	if machine.CPUFrequency() != 16_000_000 {
		panic("PY32E407: startup clock mismatch")
	}
	println("PY32E407 reported HSI frequency OK")
}
