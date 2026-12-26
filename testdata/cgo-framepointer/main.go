package main

// A function with an over-aligned stack object needs a frame pointer, which
// must survive a recover.

/*
#include <stdint.h>

static inline __attribute__((always_inline)) int aligned(int n) {
	_Alignas(256) volatile char buf[256];
	buf[n] = n;
	return buf[n] + ((uintptr_t)buf & 255);
}
*/
import "C"

import "runtime/volatile"

// Volatile, to keep the compiler from propagating the constant.
var five = volatile.Register32{Reg: 5}

func main() {
	n := int(five.Get())
	println("aligned:", callAligned(n, 10))
}

//go:noinline
func callAligned(n, a int) (result int) {
	defer func() {
		result = recover().(int) + a
	}()
	fail(int(C.aligned(C.int(n))))
	return 0
}

// This function changes the frame pointer before it panics.
//
//go:noinline
func fail(n int) {
	panic(int(C.aligned(C.int(n))))
}
