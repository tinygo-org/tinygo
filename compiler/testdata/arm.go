package main

import "device/arm"

func sev() {
	arm.SEV()
}

func wfe() {
	arm.WFE()
}

func wfi() {
	arm.WFI()
}

func sevFuncValue() func() {
	return arm.SEV
}
