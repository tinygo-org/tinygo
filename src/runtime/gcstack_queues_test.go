//go:build !baremetal && (gc.boehm || gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

// Goroutines that can only be reached through a wait queue (timers, mutexes,
// condition variables, wait groups, selects) while the main goroutine collects.

func collectParked() {
	for i := 0; i < 3; i++ {
		runtime.Gosched()
		collect()
	}
}

const queueWaiters = 12

func sleepers() {
	var wg sync.WaitGroup
	for i := 0; i < queueWaiters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := newObject(i + 100)
			time.Sleep(5 * time.Millisecond)
			a.check("sleeper")
		}(i)
	}
	collectParked()
	wg.Wait()
}

func mutexWaiters() {
	var mu sync.Mutex
	var wg sync.WaitGroup
	mu.Lock()
	for i := 0; i < queueWaiters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := newObject(i + 200)
			mu.Lock()
			a.check("mutex waiter")
			mu.Unlock()
		}(i)
	}
	collectParked()
	mu.Unlock()
	wg.Wait()
}

func condWaiters() {
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	ready := false
	var wg sync.WaitGroup
	for i := 0; i < queueWaiters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := newObject(i + 300)
			mu.Lock()
			for !ready {
				cond.Wait()
			}
			mu.Unlock()
			a.check("cond waiter")
		}(i)
	}
	collectParked()
	mu.Lock()
	ready = true
	mu.Unlock()
	cond.Broadcast()
	wg.Wait()
}

func waitGroupWaiters() {
	var gate, done sync.WaitGroup
	gate.Add(1)
	for i := 0; i < queueWaiters; i++ {
		done.Add(1)
		go func(i int) {
			defer done.Done()
			a := newObject(i + 400)
			gate.Wait()
			a.check("wait group waiter")
		}(i)
	}
	collectParked()
	gate.Done()
	done.Wait()
}

// Each goroutine selects on one shared channel and several channels that only
// its own stack references.
func selectWaiters() {
	live := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < queueWaiters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := newObject(i + 500)
			own1 := make(chan int)
			own2 := make(chan *object)
			own3 := make(chan struct{})
			select {
			case v := <-live:
				if v != 1 {
					panic("wrong value")
				}
			case <-own1:
			case <-own2:
			case own3 <- struct{}{}:
			}
			a.check("select waiter")
		}(i)
	}
	collectParked()
	for i := 0; i < queueWaiters; i++ {
		live <- 1
	}
	wg.Wait()
}

func timerWaiters() {
	var wg sync.WaitGroup
	for i := 0; i < queueWaiters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := newObject(i + 600)
			ticker := time.NewTicker(2 * time.Millisecond)
			defer ticker.Stop()
			ticks := 0
			timeout := time.After(10 * time.Millisecond)
			for done := false; !done; {
				select {
				case <-ticker.C:
					ticks++
					a.check("ticker")
				case <-timeout:
					done = true
				}
			}
			a.check("timer waiter")
		}(i)
	}
	collectParked()
	wg.Wait()
}

func TestGCStackQueues(t *testing.T) {
	t.Run("Sleep", func(t *testing.T) { sleepers() })
	t.Run("Mutex", func(t *testing.T) { mutexWaiters() })
	t.Run("Cond", func(t *testing.T) { condWaiters() })
	t.Run("WaitGroup", func(t *testing.T) { waitGroupWaiters() })
	t.Run("Select", func(t *testing.T) { selectWaiters() })
	t.Run("Timer", func(t *testing.T) { timerWaiters() })
}
