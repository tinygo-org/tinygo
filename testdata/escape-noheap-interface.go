package main

import (
	"runtime/volatile"
	"unsafe"
)

type worker interface {
	apply(*int)
}

type one struct{}

//go:noinline
func (one) apply(p *int) {
	*p++
}

//go:noinline
func walk(w worker, p *int, n int) {
	for i := 0; i < n; i++ {
		w.apply(p)
		if i+1 < n {
			p = (*int)(unsafe.Add(unsafe.Pointer(p), 4))
		}
	}
}

//go:noheap
func startup() {
	var a [3]int
	// Read SysTick CVR so interp cannot evaluate startup at compile time.
	n := int(volatile.LoadUint32(
		(*uint32)(unsafe.Pointer(uintptr(0xE000E018))),
	)%3) + 1
	walk(one{}, &a[0], n)
	println(a[0])
}

func init() {
	startup()
}

func main() {}
