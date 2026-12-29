//go:build !baremetal && (gc.boehm || gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Goroutines finish in different ways while the GC runs. A finalizer is set so
// the scheduler also collects when idle and clears finished stacks.

type gcExitCounts struct {
	returned, goexited, recovered, collected, children atomic.Int32
}

func returns(id int, wg *sync.WaitGroup, n *gcExitCounts) {
	defer wg.Done()
	o := newObject(id)
	runtime.Gosched()
	o.check("returns")
	n.returned.Add(1)
}

func goexits(id int, wg *sync.WaitGroup, n *gcExitCounts) {
	defer wg.Done()
	o := newObject(id)
	defer func() {
		collect()
		o.check("goexit deferred")
		n.goexited.Add(1)
	}()
	func() {
		p := newObject(id + 1)
		defer p.check("goexit inner deferred")
		runtime.Gosched()
		runtime.Goexit()
	}()
	panic("not reached")
}

func recovers(id int, wg *sync.WaitGroup, n *gcExitCounts) {
	defer wg.Done()
	o := newObject(id)
	func() {
		defer func() {
			recover()
			collect()
			o.check("recovers")
		}()
		panic("x")
	}()
	n.recovered.Add(1)
}

// collectsLast runs a collection as its final act, while it is finishing.
func collectsLast(id int, wg *sync.WaitGroup, n *gcExitCounts) {
	defer wg.Done()
	o := newObject(id)
	runtime.Gosched()
	collect()
	o.check("collects last")
	n.collected.Add(1)
}

// spawnsAndExits starts a child that outlives it.
func spawnsAndExits(id int, wg *sync.WaitGroup, n *gcExitCounts) {
	defer wg.Done()
	o := newObject(id)
	wg.Go(func() {
		p := newObject(id + 1)
		runtime.Gosched()
		collect()
		p.check("child")
		n.children.Add(1)
	})
	o.check("parent")
}

type gcExitMarker struct{ x int }

func TestGCStackExit(t *testing.T) {
	// Registering a finalizer enables the idle collection and the clearing of
	// finished stacks.
	m := &gcExitMarker{1}
	runtime.SetFinalizer(m, func(*gcExitMarker) {})

	const waves, perWave = 25, 4
	var wg sync.WaitGroup
	var n gcExitCounts
	for w := 0; w < waves; w++ {
		for i := 0; i < perWave; i++ {
			id := w*1000 + i*100
			wg.Add(5)
			go returns(id, &wg, &n)
			go goexits(id+10, &wg, &n)
			go recovers(id+20, &wg, &n)
			go collectsLast(id+30, &wg, &n)
			go spawnsAndExits(id+40, &wg, &n)
		}
		if w%5 == 0 {
			// Let the scheduler go idle between waves.
			time.Sleep(2 * time.Millisecond)
		}
		collect()
	}
	wg.Wait()
	collect()
	runtime.KeepAlive(m)
	for _, kind := range []struct {
		name string
		got  int32
	}{
		{"returned", n.returned.Load()},
		{"goexit", n.goexited.Load()},
		{"recovered", n.recovered.Load()},
		{"collected", n.collected.Load()},
		{"children", n.children.Load()},
	} {
		if kind.got != 100 {
			t.Errorf("%s: %d goroutines finished, want 100", kind.name, kind.got)
		}
	}
}
