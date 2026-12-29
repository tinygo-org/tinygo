//go:build !baremetal && (gc.boehm || gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"testing"
	"time"
)

// Runtime check failures are recovered while the frames above the recover
// point hold objects they did not allocate, and deferred functions collect.

var faultFailures int

// checkFault does not allocate, so calling it does not make a frame need stack slots.
func checkFault(o *object, want int) {
	if o.id != want {
		faultFailures++
		return
	}
	for i, v := range o.data {
		if v != want*31+i {
			faultFailures++
			return
		}
	}
}

func parkAndCollect(i int) {
	switch i % 3 {
	case 0:
		runtime.Gosched()
	case 1:
		time.Sleep(50 * time.Microsecond)
	}
	collect()
}

// The pool is the only other reference to its objects. A frame that takes an
// object holds the only reference until it puts it back.
var faultPool []*object

//go:noinline
func takeFault(i int) *object {
	o := faultPool[i]
	faultPool[i] = nil
	return o
}

//go:noinline
func putFault(i int, o *object) {
	faultPool[i] = o
}

var (
	faultTable   = []int{1, 2, 3}
	faultNil     *object
	faultDivisor = 0
	faultShift   = -1
)

// fault fails a runtime check without allocating.
//
//go:noinline
func fault(kind int) int {
	switch kind {
	case 0:
		return faultTable[len(faultTable)+kind]
	case 1:
		return faultNil.id
	case 2:
		return kind / faultDivisor
	case 3:
		return len(faultTable[kind:1])
	default:
		return kind << faultShift
	}
}

// fallToFault holds an object in every frame on the way down to the fault.
//
//go:noinline
func fallToFault(depth, kind, slot int) int {
	o := takeFault(slot + depth)
	n := o.data[depth%len(o.data)]
	if depth == 0 {
		n += fault(kind)
	} else {
		n += fallToFault(depth-1, kind, slot)
	}
	putFault(slot+depth, o)
	return n
}

// catchFault recovers the fault and collects before and after recovering it.
//
//go:noinline
func catchFault(depth, kind, slot int) (recovered bool) {
	defer func() {
		parkAndCollect(kind)
		recovered = recover() != nil
		parkAndCollect(kind + 1)
	}()
	fallToFault(depth, kind, slot)
	return false
}

// holdAcrossFault keeps an object across a recovered fault in a callee.
//
//go:noinline
func holdAcrossFault(depth, kind, slot int) bool {
	o := takeFault(slot)
	recovered := catchFault(depth, kind, slot+1)
	checkFault(o, slot)
	putFault(slot, o)
	return recovered
}

const (
	faultMaxDepth = 6
	faultKinds    = 5
	faultSlots    = faultMaxDepth + 2
)

func TestGCStackRuntimePanics(t *testing.T) {
	faultPool, faultFailures = nil, 0
	defer func() { faultPool = nil }()

	const rounds = 24
	for i := 0; i < rounds*faultKinds*faultSlots; i++ {
		faultPool = append(faultPool, newObject(i))
	}

	recovered := 0
	for r := 0; r < rounds; r++ {
		for kind := 0; kind < faultKinds; kind++ {
			if holdAcrossFault(r%faultMaxDepth, kind, (r*faultKinds+kind)*faultSlots) {
				recovered++
			}
		}
	}

	// The objects that fallToFault took are garbage after the fault.
	for i, o := range faultPool {
		if o == nil {
			continue
		}
		checkFault(o, i)
	}
	if want := rounds * faultKinds; recovered != want {
		t.Errorf("recovered %d faults, want %d", recovered, want)
	}
	if faultFailures != 0 {
		t.Errorf("%d objects were freed or corrupted", faultFailures)
	}
}
