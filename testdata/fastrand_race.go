package main

import (
	"sync"
	_ "unsafe"
)

//go:linkname fastrand runtime.fastrand
func fastrand() uint32

//go:linkname fastrand64 runtime.fastrand64
func fastrand64() uint64

// The xorshift generators do not repeat a value within this many calls, so a
// duplicate means two goroutines advanced the shared state from the same value.
func main() {
	const workers, calls = 8, 20000
	var wg sync.WaitGroup
	r32 := make([][]uint32, workers)
	r64 := make([][]uint64, workers)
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
			r32[w], r64[w] = a, b
		}()
	}
	wg.Wait()

	seen32 := make(map[uint32]struct{}, workers*calls)
	seen64 := make(map[uint64]struct{}, workers*calls)
	dup32, dup64 := 0, 0
	for w := range workers {
		for _, v := range r32[w] {
			if _, ok := seen32[v]; ok {
				dup32++
			}
			seen32[v] = struct{}{}
		}
		for _, v := range r64[w] {
			if _, ok := seen64[v]; ok {
				dup64++
			}
			seen64[v] = struct{}{}
		}
	}
	println("fastrand duplicates:", dup32)
	println("fastrand64 duplicates:", dup64)
}
