package runtime_test

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestTimerStopTwiceWhileFiring(t *testing.T) {
	if !runtime.TimersFireConcurrently {
		t.Skip("timer callbacks do not run concurrently with goroutines")
	}
	tm := time.NewTimer(time.Hour)
	p := unsafe.Pointer(tm)
	tn := runtime.TimerBeginFiring(p)
	if !tm.Stop() {
		t.Error("first Stop returned false for a firing timer")
	}
	if tm.Stop() {
		t.Error("second Stop returned true for a stopped timer")
	}
	if tm.Reset(time.Hour) {
		t.Error("Reset returned true for a stopped timer")
	}
	runtime.TimerFinishFiring(p, tn)
	tm.Stop()
}

func TestTimerResetWhileFiring(t *testing.T) {
	if !runtime.TimersFireConcurrently {
		t.Skip("timer callbacks do not run concurrently with goroutines")
	}
	tm := time.NewTimer(time.Hour)
	p := unsafe.Pointer(tm)
	gen := runtime.TimerBeginFiring(p)
	if !tm.Reset(time.Hour) {
		t.Error("Reset returned false for a firing timer")
	}
	runtime.TimerFinishFiring(p, gen)
	select {
	case <-tm.C:
		t.Error("old callback sent a value after Reset")
	default:
	}
	if !tm.Stop() {
		t.Error("timer is not active after Reset")
	}
}

func TestTickerResetWhileFiring(t *testing.T) {
	if !runtime.TimersFireConcurrently {
		t.Skip("timer callbacks do not run concurrently with goroutines")
	}
	tk := time.NewTicker(time.Hour)
	p := unsafe.Pointer(tk)
	gen := runtime.TimerBeginFiring(p)
	tk.Reset(time.Hour)
	runtime.TimerFinishFiring(p, gen)
	select {
	case <-tk.C:
		t.Error("old callback sent a tick after Reset")
	default:
	}
	tk.Stop()
}

func TestTickerStopWhileFiring(t *testing.T) {
	if !runtime.TimersFireConcurrently {
		t.Skip("timer callbacks do not run concurrently with goroutines")
	}
	tk := time.NewTicker(time.Millisecond)
	p := unsafe.Pointer(tk)
	gen := runtime.TimerBeginFiring(p)
	tk.Stop()
	runtime.TimerFinishFiring(p, gen)
	time.Sleep(20 * time.Millisecond)
	select {
	case <-tk.C:
		t.Error("tick after Stop")
	default:
	}
}

// The first callback must not end the second one.
func TestTimerFiringTwice(t *testing.T) {
	if !runtime.TimersFireConcurrently {
		t.Skip("timer callbacks do not run concurrently with goroutines")
	}
	tm := time.NewTimer(time.Hour)
	p := unsafe.Pointer(tm)
	first := runtime.TimerBeginFiring(p)
	tm.Reset(time.Hour)
	second := runtime.TimerBeginFiring(p)
	runtime.TimerFinishFiring(p, first)
	if !tm.Stop() {
		t.Error("Stop returned false for a firing timer")
	}
	runtime.TimerFinishFiring(p, second)
	select {
	case <-tm.C:
		t.Error("value after Stop")
	default:
	}
}
