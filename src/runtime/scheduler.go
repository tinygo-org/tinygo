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

// timerHeap is a treap of timer nodes, sorted by timer.when and then by seq so
// that timers with the same deadline keep their insertion order.
type timerHeap struct {
	root, first *timerNode
	seq         int64
}

func (h *timerHeap) peek() *timerNode {
	return h.first
}

// push adds tn to the heap. A front node goes before all nodes with the same
// deadline instead of after them.
func (h *timerHeap) push(tn *timerNode, front bool) {
	h.seq++
	tn.seq = h.seq
	if front {
		tn.seq = -h.seq
	}
	tn.prio = fastrand()
	tn.timer.node = tn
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

func (h *timerHeap) pop() *timerNode {
	return h.removeNode(h.first)
}

// remove removes the queued node of t from the heap, if there is one.
// t must not be queued in another heap.
func (h *timerHeap) remove(t *timer) *timerNode {
	if t.node == nil {
		return nil
	}
	return h.removeNode(t.node)
}

func (h *timerHeap) removeNode(tn *timerNode) *timerNode {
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
	tn.timer.node = nil
	return tn
}

// before reports whether tn goes before other in the heap.
func (tn *timerNode) before(other *timerNode) bool {
	return tn.timer.when < other.timer.when || tn.timer.when == other.timer.when && tn.seq < other.seq
}

// timerQueue is set by the first timerQueueAdd, so that programs without timers
// can drop all timer code from the scheduler.
var (
	timerQueue     *timerHeap
	timerQueueHeap timerHeap
)

func timerQueuePeek() *timerNode {
	if timerQueue == nil {
		return nil
	}
	return timerQueue.peek()
}

func timerQueueAdd(tn *timerNode) {
	timerQueue = &timerQueueHeap
	timerQueue.push(tn, false)
}

func timerQueuePop() *timerNode {
	return timerQueue.pop()
}

func timerQueueRemove(t *timer) *timerNode {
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

// firingTimers is a list of timer nodes whose callback is currently running.
// It is only used by schedulers that run timer callbacks concurrently with user
// goroutines (the threads and cores schedulers), so that a timer stopped or
// reset while its callback is running is not re-added to the timer queue by a
// periodic timer's callback. Access is protected by the scheduler's timer lock.
var firingTimers *timerNode

// firingTimersAdd marks the given timer node as currently firing. The caller
// must hold the scheduler's timer lock.
func firingTimersAdd(tn *timerNode) {
	tn.stopped = false
	tn.next = firingTimers
	firingTimers = tn
}

// firingTimersRemove removes the given timer node from the firing list. The
// caller must hold the scheduler's timer lock.
func firingTimersRemove(tn *timerNode) {
	for q := &firingTimers; *q != nil; q = &(*q).next {
		if *q == tn {
			*q = tn.next
			tn.next = nil
			return
		}
	}
}

// firingTimerStop marks a currently-firing timer as stopped, so that its
// callback will not re-add it to the queue. It returns whether the timer was
// firing and not already stopped. The caller must hold the scheduler's timer lock.
func firingTimerStop(tim *timer) bool {
	for tn := firingTimers; tn != nil; tn = tn.next {
		if tn.timer == tim {
			if tn.stopped {
				// Already stopped by an earlier call and still waiting
				// for its callback to finish: it is no longer active.
				return false
			}
			tn.stopped = true
			if tim.isChan {
				tim.suppressedCallback = true
			}
			return true
		}
	}
	return false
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
