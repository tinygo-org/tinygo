package sync_test

import (
	"runtime"
	"sync"
	"testing"
)

type testItem struct {
	val int
}

func TestPool(t *testing.T) {
	p := sync.Pool{
		New: func() any {
			return &testItem{}
		},
	}

	i1P := p.Get()
	if i1P == nil {
		t.Error("pool with New returned nil")
	}
	i1 := i1P.(*testItem)
	if got, want := i1.val, 0; got != want {
		t.Errorf("empty pool item value: got %v, want %v", got, want)
	}
	i1.val = 1

	i2 := p.Get().(*testItem)
	if got, want := i2.val, 0; got != want {
		t.Errorf("empty pool item value: got %v, want %v", got, want)
	}
	i2.val = 2

	p.Put(i1)

	i3 := p.Get().(*testItem)
	if got, want := i3.val, 1; got != want {
		t.Errorf("pool with item value: got %v, want %v", got, want)
	}
}

func TestPool_noNew(t *testing.T) {
	p := sync.Pool{}

	i1 := p.Get()
	if i1 != nil {
		t.Errorf("pool without New returned %v, want nil", i1)
	}
}

func TestPoolDropsAfterTwoCollections(t *testing.T) {
	p := sync.Pool{New: func() any { return &testItem{} }}
	p.Put(&testItem{val: 7})
	runtime.GC()
	if x := p.Get().(*testItem); x.val != 7 {
		t.Errorf("item lost after one collection: got %v", x.val)
	}
	p.Put(&testItem{val: 8})
	runtime.GC()
	runtime.GC()
	if x := p.Get().(*testItem); x.val != 0 {
		t.Errorf("item kept after two collections: got %v", x.val)
	}
}

func TestPoolOtherGoroutine(t *testing.T) {
	p := sync.Pool{New: func() any { return &testItem{} }}
	done := make(chan struct{})
	go func() {
		p.Put(&testItem{val: 5})
		close(done)
	}()
	<-done
	if x := p.Get().(*testItem); x.val != 5 {
		t.Errorf("item put by another goroutine: got %v, want 5", x.val)
	}
}

func TestPoolConcurrent(t *testing.T) {
	var p sync.Pool
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				x, _ := p.Get().(*testItem)
				if x == nil {
					x = &testItem{}
				}
				x.val++
				p.Put(x)
			}
		}()
	}
	wg.Wait()
}
