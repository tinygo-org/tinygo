package main

import (
	"sync"
	_ "unsafe"
)

//go:linkname fastrand runtime.fastrand
func fastrand() uint32

//go:linkname fastrand64 runtime.fastrand64
func fastrand64() uint64

// Keep the same as src/runtime/algorithm.go.
func xorshift32(x uint32) uint32 {
	x ^= x << 7
	x ^= x >> 1
	x ^= x << 9
	return x
}

// Keep the same as src/runtime/algorithm.go.
func xorshiftMult64(x uint64) uint64 {
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	return x * 2685821657736338717
}

// Each value must follow from the previous one in the same goroutine. A jump
// means another thread advanced the state. A zero means the state was never
// seeded, and would repeat forever.
func main() {
	const workers, calls = 8, 20000
	var wg sync.WaitGroup
	jumps32 := make([]int, workers)
	jumps64 := make([]int, workers)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := make([]uint32, calls)
			b := make([]uint64, calls)
			for i := range calls {
				a[i] = fastrand()
				b[i] = fastrand64()
			}
			for i := 1; i < calls; i++ {
				if a[i] == 0 || a[i] != xorshift32(a[i-1]) {
					jumps32[w]++
				}
				if b[i] == 0 || b[i] != xorshiftMult64(b[i-1]) {
					jumps64[w]++
				}
			}
		}()
	}
	wg.Wait()

	total32, total64 := 0, 0
	for w := range workers {
		total32 += jumps32[w]
		total64 += jumps64[w]
	}
	if total32 == 0 {
		println("fastrand sequences: ok")
	} else {
		println("fastrand sequences: broken", total32)
	}
	if total64 == 0 {
		println("fastrand64 sequences: ok")
	} else {
		println("fastrand64 sequences: broken", total64)
	}
}
