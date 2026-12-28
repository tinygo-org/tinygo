package main

import (
	"device/avr"
	"runtime/interrupt"
	"runtime/volatile"
)

var done volatile.Register8

func main() {
	println("main:", interrupt.In())

	interrupt.New(avr.IRQ_TIMER2_OVF, func(interrupt.Interrupt) {
		avr.TIMSK2.Set(avr.TIMSK2_OCIE2A)
		println("handler:", interrupt.In())
		avr.SEI()
		for i := 0; i < 10000 && avr.TIMSK2.Get() != 0; i++ {
		}
		avr.CLI()
		println("after nested handler:", interrupt.In())
		done.Set(1)
	}).Enable()
	interrupt.New(avr.IRQ_TIMER2_COMPA, func(interrupt.Interrupt) {
		avr.TIMSK2.Set(0)
		println("nested handler:", interrupt.In())
	}).Enable()

	// Start Timer2 and wait for its overflow interrupt.
	avr.TCCR2B.Set(avr.TCCR2B_CS20)
	avr.TIMSK2.Set(avr.TIMSK2_TOIE2)
	for i := 0; i < 10000 && done.Get() == 0; i++ {
	}

	println("main:", interrupt.In())
}
