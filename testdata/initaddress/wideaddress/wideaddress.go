package wideaddress

import "unsafe"

var x int

// On a 32-bit target, s is 8 bytes: a, then the address of x.
var s = struct {
	a uint32
	p *int
}{1, &x}

// n holds a and the address of x.
var n = *(*uint64)(unsafe.Pointer(&s))

// Print compares the initial values with values from run time.
func Print() {
	println(n == *(*uint64)(unsafe.Pointer(&s)), n != 0)
}
