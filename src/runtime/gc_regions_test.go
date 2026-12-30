//go:build gc.conservative || gc.precise

package runtime_test

// Tests for the heap regions of the block GC. Run them over a heap split in
// three regions with:
//
//	tinygo test -tags=gc.regionstest -run=GCRegions runtime

import (
	"runtime"
	"runtime/memory"
	"testing"
	"unsafe"
)

type regionNode struct {
	next *regionNode
	data []byte
	seed byte
}

func fillRegionNode(n *regionNode) {
	for i := range n.data {
		n.data[i] = n.seed + byte(i)
	}
}

func checkRegionNode(t *testing.T, n *regionNode) {
	for i := range n.data {
		if n.data[i] != n.seed+byte(i) {
			t.Fatalf("object %p was overwritten at offset %d", n, i)
		}
	}
}

func TestGCRegionsInvariants(t *testing.T) {
	var keep *regionNode
	for round := 0; round < 4; round++ {
		for i := 0; i < 2000; i++ {
			n := &regionNode{data: make([]byte, 1+(i*37)%120), seed: byte(i + round)}
			fillRegionNode(n)
			if i%16 == 0 {
				n.next = keep
				keep = n
			}
		}
		runtime.GC()
		if msg := runtime.GCCheckRegions(); msg != "" {
			t.Fatalf("round %d: %s", round, msg)
		}
		for n := keep; n != nil; n = n.next {
			checkRegionNode(t, n)
		}
		if round == 1 {
			keep = nil
		}
	}
}

// allSeen reports whether every region that serves new holds an object.
func allSeen(seen []bool) bool {
	for r, ok := range seen {
		if !ok && runtime.GCRegionGeneral(r) {
			return false
		}
	}
	return true
}

func TestGCRegionsUseAll(t *testing.T) {
	regions := runtime.GCHeapRegions()
	if regions == 1 {
		t.Skip("single heap region")
	}
	runtime.GC()

	// An object larger than the extra regions must go to the primary region.
	big := make([]byte, 40<<10)
	if r := runtime.GCRegionOf(unsafe.Pointer(&big[0])); r != regions-1 {
		t.Errorf("large object in region %d, want %d", r, regions-1)
	}

	// The primary region is used first, so fill it with large objects. The
	// test does not rely on freeing them, because a conservative GC may keep
	// them alive.
	var fillers [][]byte
	for i := 0; i < 64; i++ {
		largest := runtime.GCLargestFree(regions - 1)
		if largest < 64<<10 {
			break
		}
		fillers = append(fillers, make([]byte, largest-256))
	}

	seen := make([]bool, regions)
	for _, f := range fillers {
		if r := runtime.GCRegionOf(unsafe.Pointer(&f[0])); r >= 0 {
			seen[r] = true
		}
	}
	var keep *regionNode
	for i := 0; i < 20000 && !allSeen(seen); i++ {
		n := &regionNode{data: make([]byte, 48), seed: byte(i)}
		fillRegionNode(n)
		n.next = keep
		keep = n
		if r := runtime.GCRegionOf(unsafe.Pointer(n)); r >= 0 {
			seen[r] = true
		}
		if r := runtime.GCRegionOf(unsafe.Pointer(&n.data[0])); r >= 0 {
			seen[r] = true
		}
	}
	for r, ok := range seen {
		if ok != runtime.GCRegionGeneral(r) {
			t.Errorf("region %d: has objects %v, serves new %v", r, ok, runtime.GCRegionGeneral(r))
		}
	}

	runtime.GC()
	if msg := runtime.GCCheckRegions(); msg != "" {
		t.Fatal(msg)
	}
	for n := keep; n != nil; n = n.next {
		checkRegionNode(t, n)
	}
	runtime.KeepAlive(big)
	runtime.KeepAlive(fillers)
}

// regionWithCaps returns the first heap region that has all the caps and does
// not serve new, or -1.
func regionWithCaps(caps memory.Caps) int {
	for r := 0; r < runtime.GCHeapRegions(); r++ {
		if memory.Caps(runtime.GCRegionCaps(r))&caps == caps && !runtime.GCRegionGeneral(r) {
			return r
		}
	}
	return -1
}

func TestGCRegionsCaps(t *testing.T) {
	special := regionWithCaps(memory.Retained)
	if special < 0 {
		t.Skip("no heap region that only serves caps")
	}

	// Objects in caps memory keep the objects they point to alive.
	var keep *regionNode
	for i := 0; i < 200; i++ {
		n := memory.New[regionNode](memory.Retained)
		if r := runtime.GCRegionOf(unsafe.Pointer(n)); r != special {
			t.Fatalf("memory.New(Retained) in region %d, want %d", r, special)
		}
		if memory.CapsOf(unsafe.Pointer(n))&memory.Retained == 0 {
			t.Fatal("CapsOf does not report Retained")
		}
		n.data = make([]byte, 40)
		n.seed = byte(i)
		fillRegionNode(n)
		n.next = keep
		keep = n
		regionSink = new(regionNode) // garbage, to make the GC run
	}
	buf := memory.MakeSlice[byte](memory.Retained, 100, 200)
	if len(buf) != 100 || cap(buf) != 200 {
		t.Fatalf("MakeSlice: len %d cap %d", len(buf), cap(buf))
	}
	if r := runtime.GCRegionOf(unsafe.Pointer(&buf[0])); r != special {
		t.Errorf("memory.MakeSlice(Retained) in region %d, want %d", r, special)
	}
	for _, b := range buf[:cap(buf)] {
		if b != 0 {
			t.Fatal("MakeSlice memory is not zeroed")
		}
	}

	// Ordinary allocations never go to a region that only serves caps.
	for i := 0; i < 5000; i++ {
		p := new([4]uintptr)
		if runtime.GCRegionOf(unsafe.Pointer(p)) == special {
			t.Fatal("new allocated in a caps only region")
		}
	}

	runtime.GC()
	if msg := runtime.GCCheckRegions(); msg != "" {
		t.Fatal(msg)
	}
	count := 0
	for n := keep; n != nil; n = n.next {
		checkRegionNode(t, n)
		count++
	}
	if count != 200 {
		t.Errorf("found %d objects after GC, want 200", count)
	}

	// The memory is collected once it is not referenced.
	largest := runtime.GCLargestFree(special)
	keep = nil
	buf = nil
	runtime.GC()
	if after := runtime.GCLargestFree(special); after <= largest {
		t.Errorf("caps region not collected: largest free %d after GC, want > %d", after, largest)
	}
	for i := 0; i < 200; i++ {
		regionSink = memory.New[regionNode](memory.Retained)
	}
	if memory.CapsOf(unsafe.Pointer(new(int))) == 0 {
		t.Error("CapsOf returns 0 for heap memory")
	}
	if memory.CapsOf(unsafe.Pointer(&regionGlobal)) != 0 {
		t.Error("CapsOf is not 0 for a global")
	}
}

var (
	regionGlobal int
	regionSink   *regionNode
)
