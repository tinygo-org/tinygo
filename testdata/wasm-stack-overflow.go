package main

import "os"

//go:noinline
func touch(p *[1024]byte, n int) { p[n&1023] = byte(n) }

//go:noinline
func mix(a, b int) int { return a + b&1 }

//go:noinline
func fill(n int) int {
	var p [1024]byte
	for i := range p {
		p[i] = byte(i*7 + n)
	}
	return int(p[(n*13)&1023])
}

// deep has a 16 KB frame that it only writes when n is negative, so an
// overflow can skip the stack canary.
//
//go:noinline
func deep(n int) int {
	if n < 0 {
		var a0, a1, a2, a3, a4, a5, a6, a7 [1024]byte
		var a8, a9, a10, a11, a12, a13, a14, a15 [1024]byte
		touch(&a0, n)
		touch(&a1, n)
		touch(&a2, n)
		touch(&a3, n)
		touch(&a4, n)
		touch(&a5, n)
		touch(&a6, n)
		touch(&a7, n)
		touch(&a8, n)
		touch(&a9, n)
		touch(&a10, n)
		touch(&a11, n)
		touch(&a12, n)
		touch(&a13, n)
		touch(&a14, n)
		touch(&a15, n)
		return int(a0[1] + a1[1] + a2[1] + a3[1] + a4[1] + a5[1] + a6[1] + a7[1] +
			a8[1] + a9[1] + a10[1] + a11[1] + a12[1] + a13[1] + a14[1] + a15[1])
	}
	if n == 0 {
		return fill(n)
	}
	return mix(deep(n-1), n)
}

func main() {
	// Blocked goroutines make the next stack a new allocation above guard.
	block := make(chan struct{})
	for i := 0; i < 16; i++ {
		go func() { <-block }()
	}
	guard := make([]byte, 256<<10)
	for i := range guard {
		guard[i] = 0xaa
	}
	depth := int(os.Args[1][0] - '0')
	done := make(chan int)
	go func() { done <- deep(depth) }()
	<-done
	changed := 0
	for _, b := range guard {
		if b != 0xaa {
			changed++
		}
	}
	println("guard bytes changed:", changed)
}
