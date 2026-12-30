package main

import "device"

func asm() {
	device.Asm("nop")
}

func asmFull() {
	device.AsmFull("nop", nil)
}

func main() {}
