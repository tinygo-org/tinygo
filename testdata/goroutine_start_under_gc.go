// Goroutines start other goroutines while the GC runs.
// The GC must be able to stop a thread that is starting a goroutine.
package main

import (
	"runtime"
	"sync"
	"sync/atomic"
)

const (
	starters = 4
	starts   = 2000
)

func main() {
	var stop atomic.Bool
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		for !stop.Load() {
			runtime.GC()
			runtime.Gosched()
		}
	}()

	var started atomic.Uint32
	var wg sync.WaitGroup
	for i := 0; i < starters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < starts; j++ {
				done := make(chan struct{})
				go func() {
					started.Add(1)
					close(done)
				}()
				<-done
			}
		}()
	}
	wg.Wait()
	stop.Store(true)
	<-collected

	if n := started.Load(); n != starters*starts {
		println("FAIL started", n)
		return
	}
	println("goroutine start under gc ok")
}
