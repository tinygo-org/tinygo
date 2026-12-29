//go:build tinygo.wasm && (gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"testing"
)

// Rounds of leaked goroutines next to live ones that hold objects while parked.
// Freed stacks get reused, and the heap must not grow.

const (
	soakRounds  = 60
	soakLeaked  = 200
	soakLive    = 16
	soakWarmup  = 10
	soakMaxGrow = 4 << 20
)

//go:noinline
func spawnLeaked(round int) {
	for i := 0; i < soakLeaked; i++ {
		ch := make(chan int)
		o := newObject(round*1000 + i)
		go func() {
			<-ch
			o.check("leaked")
		}()
	}
}

//go:noinline
func spawnLive(round int, done chan struct{}) {
	for i := 0; i < soakLive; i++ {
		go func(i int) {
			o := newObject(round*1000 + 500 + i)
			runtime.Gosched()
			runtime.GC()
			o.check("live")
			done <- struct{}{}
		}(i)
	}
}

func TestGCStackSoak(t *testing.T) {
	if runtime.GOOS == "wasip3" {
		t.Skip("each goroutine is a thread, which the GC cannot free while it is blocked")
	}
	var baseline uint64
	done := make(chan struct{})
	for round := 0; round < soakRounds; round++ {
		spawnLeaked(round)
		spawnLive(round, done)
		for i := 0; i < soakLive; i++ {
			<-done
		}
		if round == soakWarmup {
			baseline = heapInuse()
		}
	}
	final := heapInuse()
	if final > baseline+soakMaxGrow {
		t.Errorf("heap grew from %d to %d bytes", baseline, final)
	}
}
