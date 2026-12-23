package main

import "runtime/interrupt"

type node struct{ next *node }

var (
	list     *node
	bytes    []byte
	str      string
	callback func()
	index    int
	array    [4]int
	dev      device
)

func main() {
	interrupt.New(1, func(interrupt.Interrupt) {
		list = &node{list}
	}).Enable()
	interrupt.New(2, handler).Enable()
	interrupt.New(3, func(interrupt.Interrupt) {
		// These do not allocate, or only allocate before a panic.
		array[index]++
		callback()
		if index > 100 {
			panic("bad index " + str)
		}
	}).Enable()
	interrupt.New(4, dev.handleInterrupt).Enable()
	for {
		println(list, len(bytes), str, array[index], len(dev.data))
	}
}

func handler(interrupt.Interrupt) {
	bytes = append(bytes, 1)
	helper()
}

func helper() {
	str += "x"
}

type device struct{ data []byte }

func (d *device) handleInterrupt(interrupt.Interrupt) {
	d.data = append(d.data, 1)
}

// ERROR: interrupt-alloc.go:19:15: heap allocation in interrupt handler main.main$1
// ERROR: interrupt-alloc.go:37:16: heap allocation in interrupt handler main.handler
// ERROR: interrupt-alloc.go:42:2: heap allocation in interrupt handler main.handler -> main.helper
// ERROR: interrupt-alloc.go:48:17: heap allocation in interrupt handler (*main.device).handleInterrupt
