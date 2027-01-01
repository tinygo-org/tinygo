package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// Main adds timers that goroutines on all cores also use, while another goroutine
// keeps the GC busy. Main must not allocate while it holds the lock of a timer, or
// it can lose its core and leave the others spinning on that lock forever.

const users = 8

func main() {
	// Let the other cores start and go idle.
	time.Sleep(50 * time.Millisecond)

	c := time.NewTimer(time.Hour)
	ready := make(chan struct{}, 1)
	grow(c, 100, func() { c.Reset(time.Hour) }, func() {
		c.Reset(time.Hour)
		ready <- struct{}{}
		select {
		case <-c.C:
		case <-ready:
		}
	})
	println("receive grows the queue: ok")

	t := time.AfterFunc(time.Hour, func() {})
	grow(t, 250, func() { t.Stop() }, func() { t.Reset(time.Hour) })
	println("Reset grows the queue: ok")
}

// grow adds n timers while other goroutines call use. Each step stops t before
// it adds a timer, so the call to add makes the queue longer than before.
func grow(t *time.Timer, n int, use, add func()) {
	var done atomic.Bool
	var wg sync.WaitGroup
	loop := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !done.Load() {
				f()
				runtime.Gosched()
			}
		}()
	}
	for i := 0; i < users; i++ {
		loop(use)
	}
	loop(runtime.GC)

	added := make([]*time.Timer, n)
	for i := range added {
		t.Stop()
		added[i] = time.AfterFunc(time.Hour, func() {})
		add()
	}
	done.Store(true)
	wg.Wait()
	for _, tm := range added {
		tm.Stop()
	}
}
