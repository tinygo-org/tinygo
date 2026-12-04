package main

import "unsafe"

var sink []struct{}

//go:noinline
func size() int { return 65536 }

//go:noinline
func one() int { return 1 }

func mustPanic(name string, f func()) {
	defer func() {
		println(name, recover() != nil)
	}()
	f()
}

func main() {
	if unsafe.Sizeof(uintptr(0)) == 2 {
		var a [65536]struct{}
		mustPanic("arrayFull", func() { sink = a[:] })

		s := a[:65535:65535]
		println("arrayLimit", len(s), cap(s))
		s = a[1:]
		println("arrayOffset", len(s), cap(s))

		s = a[one():]
		println("arrayDynamic", len(s), cap(s))
		mustPanic("arrayDynamicFull", func() { sink = a[:size():size()] })

		mustPanic("makeConstant", func() { sink = make([]struct{}, 65536) })
		mustPanic("makeRuntime", func() { sink = make([]struct{}, size()) })

		s = make([]struct{}, 32768)
		s = append(s, struct{}{})
		println("appendSmall", len(s), cap(s))

		s = make([]struct{}, 65535)
		mustPanic("appendOverflow", func() {
			s = append(s, struct{}{})
			sink = s
		})
	} else {
		println("arrayFull true")
		println("arrayLimit 65535 65535")
		println("arrayOffset 65535 65535")
		println("arrayDynamic 65535 65535")
		println("arrayDynamicFull true")
		println("makeConstant true")
		println("makeRuntime true")
		println("appendSmall 32769 32769")
		println("appendOverflow true")
	}
}
