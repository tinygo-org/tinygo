package main

// Two cores call atomic.Value.Store, one of them with interrupts disabled.
// Store must not change the interrupt state of either core.

import (
	"device/riscv"
	"runtime/interrupt"
	"sync/atomic"
)

const iterations = 200000

var (
	stored           any = 1
	mainDone, goDone atomic.Bool
)

func interruptsEnabled() bool {
	return riscv.MSTATUS.Get()&riscv.MSTATUS_MIE != 0
}

func main() {
	disabled := make(chan int)
	go func() {
		count := 0
		for i := 0; i < iterations || !mainDone.Load(); i++ {
			var v atomic.Value
			v.Store(stored)
			if !interruptsEnabled() {
				count++
				riscv.MSTATUS.SetBits(riscv.MSTATUS_MIE)
			}
			if i == iterations-1 {
				goDone.Store(true)
			}
		}
		disabled <- count
	}()

	enabled := 0
	for i := 0; i < iterations || !goDone.Load(); i++ {
		mask := interrupt.Disable()
		var v atomic.Value
		v.Store(stored)
		if interruptsEnabled() {
			enabled++
		}
		interrupt.Restore(mask)
		if i == iterations-1 {
			mainDone.Store(true)
		}
	}
	println("stores that disabled interrupts:", <-disabled)
	println("stores that enabled interrupts:", enabled)
}
