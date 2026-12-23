// The only references to these objects are in callee-saved registers across
// runtime.GC. The goroutine stack must be scanned while scanCurrentStack still
// has those registers pushed. This failed on cortex-m-qemu at -opt=0 and -opt=z.
package main

import "runtime"

type obj struct {
	magic uint32
	pad   [25]uint32
}

var churn [32]*obj

// newObj returns its object, so the object cannot move to the stack of many.
//
//go:noinline
func newObj(magic uint32) *obj {
	return &obj{magic: magic}
}

//go:noinline
func many() {
	a, b, c, d := newObj(1), newObj(2), newObj(3), newObj(4)
	e, f, g, h := newObj(5), newObj(6), newObj(7), newObj(8)
	runtime.GC()
	for i := range churn {
		churn[i] = &obj{magic: 0xffffffff}
	}
	ps := [...]*obj{a, b, c, d, e, f, g, h}
	for i, p := range ps {
		if p.magic != uint32(i+1) {
			println("object", i, "magic", p.magic)
			panic("live object collected")
		}
	}
}

func main() {
	many()
	println("ok")
}
