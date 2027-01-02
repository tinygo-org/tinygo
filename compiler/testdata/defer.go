package main

import "unsafe"

func external()

func deferSimple() {
	defer func() {
		print(3)
	}()
	external()
}

func noPanicCall() {
	print(1)
}

func deferNoPanicCall() {
	defer func() {
		print(2)
	}()
	noPanicCall()
}

func noPanicArithmetic(a, b int) bool {
	return a+b > 3
}

func deferNoPanicArithmetic(a, b int) bool {
	defer func() {
		print(4)
	}()
	return noPanicArithmetic(a, b)
}

func panicDivide(a, b int) int {
	return a / b
}

func deferPanicDivide(a, b int) int {
	defer func() {
		print(6)
	}()
	return panicDivide(a, b)
}

func deferMultiple() {
	defer func() {
		print(3)
	}()
	defer func() {
		print(5)
	}()
	external()
}

func deferInfiniteLoop() {
	for {
		defer print(8)
	}
}

func deferLoop() {
	for i := 0; i < 10; i++ {
		defer print(i)
	}
}

func deferBetweenLoops() {
	for i := 0; i < 10; i++ {
	}
	defer print(1)
	for i := 0; i < 10; i++ {
	}
}

type point struct {
	x, y int
}

func storeAlloc(v int) int {
	p := &point{}
	p.x = v
	return p.y
}

func deferStoreAlloc(v int) int {
	defer func() {
		print(9)
	}()
	return storeAlloc(v)
}

func loadZeroSize(p *struct{}) struct{} {
	return *p
}

func deferLoadZeroSize(p *struct{}) {
	defer func() {
		print(10)
	}()
	loadZeroSize(p)
}

type namedPointer unsafe.Pointer

func loadNamedUnsafePointer(p namedPointer) int {
	return *(*int)(p)
}

func deferLoadNamedUnsafePointer(p namedPointer) int {
	defer func() {
		print(11)
	}()
	return loadNamedUnsafePointer(p)
}

func storeParam(p *int) {
	*p = 1
}

func deferStoreParam(p *int) {
	defer func() {
		print(12)
	}()
	storeParam(p)
}

func indexArray(v int) int {
	var buf [4]int
	buf[1] = v
	return copy(buf[:2], buf[1:])
}

func deferIndexArray(v int) int {
	defer func() {
		print(13)
	}()
	return indexArray(v)
}

func sliceArray(n int) int {
	var buf [4]int
	return len(buf[:n])
}

func deferSliceArray(n int) int {
	defer func() {
		print(14)
	}()
	return sliceArray(n)
}

func deferArgument(p *int) {
	defer storeParam(p)
	external()
}

func deferSameFunction(p, q *int) {
	defer storeParam(p)
	defer storeParam(q)
	external()
}
