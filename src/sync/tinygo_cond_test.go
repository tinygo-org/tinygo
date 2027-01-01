package sync_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestCondSignal tests waiting on a Cond and notifying it with Signal.
func TestTinyGoCondSignal(t *testing.T) {
	// Create a Cond with a normal mutex.
	cond := sync.Cond{
		L: &sync.Mutex{},
	}
	cond.L.Lock()

	// Start a goroutine to signal us once we wait.
	var signaled atomic.Uint32
	go func() {
		// Wait for the test goroutine to wait.
		cond.L.Lock()
		defer cond.L.Unlock()

		// Send a signal to the test goroutine.
		signaled.Store(1)
		cond.Signal()
	}()

	// Wait for a signal.
	// This will unlock the mutex, and allow the spawned goroutine to run.
	cond.Wait()
	if signaled.Load() == 0 {
		t.Error("wait returned before a signal was sent")
	}
}

func TestTinyGoCondBroadcast(t *testing.T) {
	// Create a Cond with an RWMutex.
	var mu sync.RWMutex
	cond := sync.Cond{
		L: mu.RLocker(),
	}

	// Start goroutines to wait for the broadcast.
	var wg sync.WaitGroup
	const n = 5
	for range n {
		wg.Add(1)
		mu.RLock()
		go func() {
			defer wg.Done()

			cond.Wait()
		}()
	}

	// Wait for all goroutines to start waiting.
	mu.Lock()

	// Broadcast to all of the waiting goroutines.
	cond.Broadcast()

	// Wait for all spawned goroutines to process the broadcast.
	mu.Unlock()
	wg.Wait()
}

// TestCondUnlockNotify verifies that a signal is processed even if it happens during the mutex unlock in Wait.
func TestCondUnlockNotify(t *testing.T) {
	// Create a Cond that signals itself when waiting.
	var cond sync.Cond
	cond.L = fakeLocker{cond.Signal}

	cond.Wait()
}

// fakeLocker is a fake sync.Locker where unlock calls an arbitrary function.
type fakeLocker struct {
	unlock func()
}

func (l fakeLocker) Lock()   {}
func (l fakeLocker) Unlock() { l.unlock() }

// blockingUnlocker is a Mutex with an Unlock that blocks for a moment.
type blockingUnlocker struct {
	sync.Mutex
	block   func()
	unlocks atomic.Uint32
}

func (l *blockingUnlocker) Unlock() {
	l.Mutex.Unlock()
	l.unlocks.Add(1)
	l.block()
}

// TestCondBlockingUnlock checks that Wait works when Unlock uses the scheduler.
func TestCondBlockingUnlock(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block func()
	}{
		{"Sleep", func() { time.Sleep(time.Millisecond) }},
		{"Channel", func() {
			c := make(chan int)
			go func() { c <- 1 }()
			<-c
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const waiters = 3
			l := &blockingUnlocker{block: tc.block}
			cond := sync.NewCond(l)
			var signaled, early atomic.Uint32
			done := make(chan struct{}, waiters+1)

			// This goroutine must not end up on the list of the Cond.
			go func() {
				time.Sleep(40 * time.Millisecond)
				done <- struct{}{}
			}()
			for range waiters {
				go func() {
					l.Mutex.Lock()
					cond.Wait()
					if signaled.Load() == 0 {
						early.Add(1)
					}
					l.Mutex.Unlock()
					done <- struct{}{}
				}()
			}

			// A waiter counts from the moment that it calls Unlock.
			for l.unlocks.Load() != waiters {
				time.Sleep(time.Millisecond)
			}
			time.Sleep(20 * time.Millisecond)
			signaled.Store(1)
			cond.Broadcast()
			timeout := time.After(10 * time.Second)
			for i := range waiters + 1 {
				select {
				case <-done:
				case <-timeout:
					t.Fatalf("only %d of %d goroutines finished", i, waiters+1)
				}
			}
			if n := early.Load(); n != 0 {
				t.Errorf("%d waiters returned before the signal", n)
			}
		})
	}
}

// TestCondSignalOrder checks that Signal wakes the oldest waiter, like Go does.
func TestCondSignalOrder(t *testing.T) {
	const waiters = 5
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	ready := make(chan struct{})
	woken := make(chan int)
	for i := range waiters {
		go func() {
			mu.Lock()
			ready <- struct{}{}
			cond.Wait()
			mu.Unlock()
			woken <- i
		}()
		<-ready
		// The lock is free once the goroutine waits.
		mu.Lock()
		mu.Unlock()
	}
	for want := range waiters {
		cond.Signal()
		if got := <-woken; got != want {
			t.Errorf("woke waiter %d, want %d", got, want)
		}
	}
}
