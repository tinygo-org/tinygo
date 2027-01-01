package runtime

import "internal/task"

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

// timerHeap is a treap of timers, sorted by timer.when and then by seq so
// that timers with the same deadline keep their insertion order.
type timerHeap struct {
	root, first *timer
	seq         int64
}

func (h *timerHeap) peek() *timer {
	return h.first
}

// push adds tn to the heap. A front node goes before all nodes with the same
// deadline instead of after them.
func (h *timerHeap) push(tn *timer, front bool) {
	h.seq++
	tn.seq = h.seq
	if front {
		tn.seq = -h.seq
	}
	tn.prio = fastrand()
	tn.gen++
	tn.queued = true
	if h.first == nil || tn.before(h.first) {
		h.first = tn
	}

	// Find the place for tn. Parents have a higher or equal prio.
	slot := &h.root
	cur := h.root
	for cur != nil && cur.prio >= tn.prio {
		tn.parent = cur
		slot = &cur.next
		if tn.before(cur) {
			slot = &cur.left
		}
		cur = *slot
	}
	*slot = tn

	// Split the subtree that was there into the nodes before and after tn.
	before, after := &tn.left, &tn.next
	beforeParent, afterParent := tn, tn
	for cur != nil {
		if tn.before(cur) {
			*after = cur
			cur.parent = afterParent
			afterParent = cur
			after = &cur.left
			cur = cur.left
		} else {
			*before = cur
			cur.parent = beforeParent
			beforeParent = cur
			before = &cur.next
			cur = cur.next
		}
	}
	*before, *after = nil, nil
}

func (h *timerHeap) pop() *timer {
	return h.removeNode(h.first)
}

// remove removes the queued node of t from the heap, if there is one.
// t must not be queued in another heap.
func (h *timerHeap) remove(t *timer) *timer {
	if !t.queued {
		return nil
	}
	return h.removeNode(t)
}

func (h *timerHeap) removeNode(tn *timer) *timer {
	if tn == h.first {
		// The first node has no left child.
		h.first = tn.parent
		for n := tn.next; n != nil; n = n.left {
			h.first = n
		}
	}

	parent := tn.parent
	slot := &h.root
	if parent != nil {
		slot = &parent.left
		if *slot != tn {
			slot = &parent.next
		}
	}

	// Join the children. All nodes in a go before those in b.
	a, b := tn.left, tn.next
	for a != nil && b != nil {
		if a.prio >= b.prio {
			*slot = a
			a.parent = parent
			parent = a
			slot = &a.next
			a = a.next
		} else {
			*slot = b
			b.parent = parent
			parent = b
			slot = &b.left
			b = b.left
		}
	}
	if a == nil {
		a = b
	}
	*slot = a
	if a != nil {
		a.parent = parent
	}

	tn.left, tn.next, tn.parent = nil, nil, nil
	tn.queued = false
	return tn
}

// before reports whether tn goes before other in the heap.
func (tn *timer) before(other *timer) bool {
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
	return timerQueue.peek()
}

func timerQueueAdd(tn *timer) {
	timerQueue = &timerQueueHeap
	timerQueue.push(tn, false)
}

func timerQueuePop() *timer {
	return timerQueue.pop()
}

func timerQueueRemove(t *timer) *timer {
	if timerQueue == nil {
		return nil
	}
	n := timerQueue.remove(t)
	if n != nil {
		scheduleLog("removed timer")
	} else {
		scheduleLog("did not remove timer")
	}
	return n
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
