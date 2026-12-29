//go:build tinygo.wasm && (gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// A goroutine blocks on a channel that only a finalizable object references.
// Resurrecting that object must keep the goroutine and its locals alive.

type finalizerHolder struct{ c chan int }

var (
	finalizerFired  atomic.Int32
	finalizerResult = make(chan int)
)

// overwriteFreeHeap allocates garbage of the size of the free heap, to reuse the
// memory that the last GC freed. It holds none of it, so the heap does not grow.
func overwriteFreeHeap() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	for n := m.HeapIdle / uint64(unsafe.Sizeof(object{})); n > 0; n-- {
		newObject(-1)
	}
}

func finalizerWorker(c chan int) {
	a := newObject(1)
	b := newObject(2)
	v := <-c
	collect()
	collect()
	a.check("worker a")
	b.check("worker b")
	finalizerResult <- v + a.id + b.id
}

//go:noinline
func setupFinalizer() {
	h := &finalizerHolder{c: make(chan int)}
	runtime.SetFinalizer(h, func(h *finalizerHolder) {
		overwriteFreeHeap()
		finalizerFired.Add(1)
		go func() { h.c <- 7 }()
	})
	go finalizerWorker(h.c)
}

func TestGCStackFinalizer(t *testing.T) {
	if runtime.GOOS != "js" {
		t.Skip("finalizers only run deterministically on the wasm target")
	}
	setupFinalizer()
	scrubWeakStack(8)
	runtime.Gosched()
	for i := 0; i < 200 && finalizerFired.Load() == 0; i++ {
		collect()
		collect()
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}
	if finalizerFired.Load() == 0 {
		t.Fatal("finalizer did not run")
	}
	if got := <-finalizerResult; got != 10 {
		t.Errorf("worker result = %d, want 10", got)
	}
}
