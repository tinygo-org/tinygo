// The program never reads these globals after the optimizer has run, but the
// GC does. Clearing them must still release the objects.
package main

import "runtime"

type block [4096]byte

type state struct {
	a, b *block
	n    int
}

var (
	pointer *block
	slice   []byte
	array   [4]*block
	pair    state
)

const numBlocks = 8

//go:noinline
func fill() {
	pointer = new(block)
	slice = make([]byte, len(block{}))
	for i := range array {
		array[i] = new(block)
		array[i][i] = 1
	}
	pair = state{new(block), new(block), 1}
}

// scrub overwrites stale pointers on the stack.
//
//go:noinline
func scrub(n int) int {
	var buf [128]int
	for i := range buf {
		buf[i] = n
	}
	return buf[n&127]
}

func heapInUse() uint64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapInuse
}

func main() {
	fill()
	scrub(1)
	before := heapInUse()

	pointer = nil
	slice = nil
	clear(array[:])
	pair = state{}
	scrub(2)
	after := heapInUse()

	// A conservative GC may still see a stale pointer.
	const want = (numBlocks - 1) * uint64(len(block{}))
	if after+want > before {
		println("cleared globals were not released:", before, "->", after)
		return
	}
	println("ok")
}
