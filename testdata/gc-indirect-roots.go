// Pointers loaded from memory that no root keeps alive must be tracked
// themselves. Each case drops the container before the collection.
package main

import "runtime"

type value struct {
	n   int
	pad [7]int
}

var sink *value

// gc frees unreachable values and reuses their memory with n = -1.
//
//go:noinline
func gc() {
	runtime.GC()
	for range 100000 {
		sink = &value{n: -1}
	}
}

//go:noinline
func mkv() *value { return &value{n: 42} }

type hugeStruct struct {
	p   *value
	pad [64]int
}

type hugeArray [65]*value

//go:noinline
func mkHugeStruct() any { return hugeStruct{p: mkv()} }

//go:noinline
func mkHugeArray() any {
	var a hugeArray
	a[3] = mkv()
	return a
}

//go:noinline
func idx() int { return 3 }

//go:noinline
func mkTuple() (*value, [8192]int) { return mkv(), [8192]int{} }

type pair struct {
	p *value
	n int
}

type getter interface{ get() int }

//go:noinline
func (s pair) get() int {
	gc()
	return s.p.n
}

//go:noinline
func mkGetter() getter { return pair{p: mkv(), n: 1} }

var deferred [3]int

//go:noinline
func checkDeferred(i int, p *value) {
	gc()
	deferred[i] = p.n
}

// The loop puts the defer records on the heap.
//
//go:noinline
func deferLoop() {
	for i := 0; i < idx(); i++ {
		defer checkDeferred(i, mkv())
	}
}

func main() {
	// Field of a type assert that aliases the interface box.
	p := mkHugeStruct().(hugeStruct).p
	gc()
	println("field:", p.n)

	// Index of the same.
	p = mkHugeArray().(hugeArray)[idx()]
	gc()
	println("index:", p.n)

	// Result extracted from an indirect call result buffer.
	p, _ = mkTuple()
	gc()
	println("extract:", p.n)

	// Value receiver loaded from the box by the inlined $invoke wrapper.
	println("invoke:", mkGetter().get())

	// Deferred call arguments and the rest of the defer list after the
	// record is unlinked.
	deferLoop()
	println("defer:", deferred[0], deferred[1], deferred[2])
}
