//go:build gc.conservative || gc.precise

package runtime_test

// Tests for the heap regions of the block GC. Run them over a heap split in
// three regions with:
//
//	tinygo test -tags=gc.regionstest -run=GCRegions runtime

import (
	"runtime"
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

func TestGCRegionsUseAll(t *testing.T) {
	regions := runtime.GCHeapRegions()
	if regions == 1 {
		t.Skip("single heap region")
	}
	runtime.GC()
	seen := make([]bool, regions)
	var keep *regionNode
	for i := 0; i < 20000; i++ {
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
		if !ok {
			t.Errorf("no object in region %d", r)
		}
	}

	// An object larger than the extra regions must go to the primary region.
	big := make([]byte, 40<<10)
	if r := runtime.GCRegionOf(unsafe.Pointer(&big[0])); r != regions-1 {
		t.Errorf("large object in region %d, want %d", r, regions-1)
	}

	runtime.GC()
	if msg := runtime.GCCheckRegions(); msg != "" {
		t.Fatal(msg)
	}
	for n := keep; n != nil; n = n.next {
		checkRegionNode(t, n)
	}
	runtime.KeepAlive(big)
}
