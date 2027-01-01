package runtime

import (
	"internal/queue"
	"internal/task"
)

const schedulerDebug = false

// Simple logging, for debugging.
func scheduleLog(msg string) {
	if schedulerDebug {
		println("---", msg)
	}
}

// Simple logging with a task pointer, for debugging.
func scheduleLogTask(msg string, t *task.Task) {
	if schedulerDebug {
		println("---", msg, t)
	}
}

// Simple logging with a channel and task pointer.
func scheduleLogChan(msg string, ch *channel, t *task.Task) {
	if schedulerDebug {
		println("---", msg, ch, t)
	}
}

// timerHeap is a priority queue of timers, sorted by timer.when and then by seq
// so that timers with the same deadline keep their insertion order.
type timerHeap struct {
	queue.PriorityQueue[timer, *timer]
	seq int64
}

// push adds tn to the heap. A front node goes before all nodes with the same
// deadline instead of after them.
func (h *timerHeap) push(tn *timer, front bool) {
	h.seq++
	tn.seq = h.seq
	if front {
		tn.seq = -h.seq
	}
	tn.gen++
	h.Push(tn)
}

// Before reports whether tn goes before other in the heap.
func (tn *timer) Before(other *timer) bool {
	return tn.when < other.when || tn.when == other.when && tn.seq < other.seq
}

// timerQueue is set by the first timerQueueAdd, so that programs without timers
// can drop all timer code from the scheduler.
var (
	timerQueue     *timerHeap
	timerQueueHeap timerHeap
)

func timerQueuePeek() *timer {
	if timerQueue == nil {
		return nil
	}
	return timerQueue.Peek()
}

func timerQueueAdd(tn *timer) {
	timerQueue = &timerQueueHeap
	timerQueue.push(tn, false)
}

func timerQueuePop() *timer {
	return timerQueue.Pop()
}

func timerQueueRemove(t *timer) bool {
	if timerQueue == nil {
		return false
	}
	removed := timerQueue.Remove(t)
	if removed {
		scheduleLog("removed timer")
	} else {
		scheduleLog("did not remove timer")
	}
	return removed
}

// startFiring marks a timer that was just popped as firing and returns its
// generation. The caller must hold the lock of its queue.
func (t *timer) startFiring() uint32 {
	t.firing = true
	return t.gen
}

// finishFiring reports whether t is still the timer that started firing with
// gen, so that a periodic timer can be queued again. The caller must hold the
// lock of its queue.
func (t *timer) finishFiring(gen uint32) bool {
	if t.gen != gen {
		// Stopped or reset while the callback was running.
		return false
	}
	t.firing = false
	return !t.stopped && t.period != 0
}

// stopFiring prevents a running callback from queueing t again. The caller must
// hold the lock of its queue.
func (t *timer) stopFiring() {
	if t.firing {
		t.firing = false
		t.gen++
		if t.isChan {
			t.suppressedCallback = true
		}
	}
}

// Goexit terminates the currently running goroutine. No other goroutines are affected.
func Goexit() {
	panicOrGoexit(nil, panicGoexit)
}

//go:linkname fips_getIndicator crypto/internal/fips140.getIndicator
func fips_getIndicator() uint8 {
	return task.Current().FipsIndicator
}

//go:linkname fips_setIndicator crypto/internal/fips140.setIndicator
func fips_setIndicator(indicator uint8) {
	// This indicator is stored per goroutine.
	task.Current().FipsIndicator = indicator
}

//go:linkname fips140_setBypass crypto/fips140.setBypass
func fips140_setBypass() {
	task.Current().FipsOnlyBypass = true
}

//go:linkname fips140_unsetBypass crypto/fips140.unsetBypass
func fips140_unsetBypass() {
	task.Current().FipsOnlyBypass = false
}

//go:linkname fips140_isBypassed crypto/fips140.isBypassed
func fips140_isBypassed() bool {
	return task.Current().FipsOnlyBypass
}
