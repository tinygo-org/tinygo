package main

import (
	"runtime"
	"time"
)

// Runtime check failures are recovered while the frames above the recover
// point hold objects they did not allocate, and deferred functions collect.

type object struct {
	id   int
	data [14]int
}

//go:noinline
func newObject(id int) *object {
	o := &object{id: id}
	for i := range o.data {
		o.data[i] = id*31 + i
	}
	return o
}

var failures int

// check does not allocate, so calling it does not make a frame need stack slots.
func (o *object) check(want int) {
	if o.id != want {
		failures++
		return
	}
	for i, v := range o.data {
		if v != want*31+i {
			failures++
			return
		}
	}
}

func churn() {
	const batches = 48
	var all [][]*object
	for i := 0; i < batches; i++ {
		var batch []*object
		for j := 0; j < 8; j++ {
			batch = append(batch, newObject(-1-j))
		}
		all = append(all, batch)
	}
	runtime.KeepAlive(all)
}

func collect(i int) {
	switch i % 3 {
	case 0:
		runtime.Gosched()
	case 1:
		time.Sleep(50 * time.Microsecond)
	}
	runtime.GC()
	churn()
}

// The pool is the only other reference to its objects. A frame that takes an
// object holds the only reference until it puts it back.
var pool []*object

//go:noinline
func take(i int) *object {
	o := pool[i]
	pool[i] = nil
	return o
}

//go:noinline
func put(i int, o *object) {
	pool[i] = o
}

var (
	table   = []int{1, 2, 3}
	nilPtr  *object
	divisor = 0
	shift   = -1
)

// fault fails a runtime check without allocating.
//
//go:noinline
func fault(kind int) int {
	switch kind {
	case 0:
		return table[len(table)+kind]
	case 1:
		return nilPtr.id
	case 2:
		return kind / divisor
	case 3:
		return len(table[kind:1])
	default:
		return kind << shift
	}
}

// fall holds an object in every frame on the way down to the fault.
//
//go:noinline
func fall(depth, kind, slot int) int {
	o := take(slot + depth)
	n := o.data[depth%len(o.data)]
	if depth == 0 {
		n += fault(kind)
	} else {
		n += fall(depth-1, kind, slot)
	}
	put(slot+depth, o)
	return n
}

// catch recovers the fault and collects before and after recovering it.
//
//go:noinline
func catch(depth, kind, slot int) (recovered bool) {
	defer func() {
		collect(kind)
		recovered = recover() != nil
		collect(kind + 1)
	}()
	fall(depth, kind, slot)
	return false
}

// hold keeps an object across a recovered fault in a callee.
//
//go:noinline
func hold(depth, kind, slot int) bool {
	o := take(slot)
	recovered := catch(depth, kind, slot+1)
	o.check(slot)
	put(slot, o)
	return recovered
}

const (
	maxDepth = 6
	kinds    = 5
	slots    = maxDepth + 2
)

func main() {
	const rounds = 24
	for i := 0; i < rounds*kinds*slots; i++ {
		pool = append(pool, newObject(i))
	}

	recovered := 0
	for r := 0; r < rounds; r++ {
		for kind := 0; kind < kinds; kind++ {
			if hold(r%maxDepth, kind, (r*kinds+kind)*slots) {
				recovered++
			}
		}
	}

	// The objects that fall took are garbage after the fault.
	for i, o := range pool {
		if o == nil {
			continue
		}
		o.check(i)
	}
	println("recovered:", recovered, "failures:", failures)
}
