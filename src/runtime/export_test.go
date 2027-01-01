package runtime

import "internal/abi"

// HeapTimer and TimerHeap expose the timer heap to the runtime_test package.
type HeapTimer = timer

type TimerHeap struct {
	h timerHeap
}

func NewHeapTimer(when int64) *HeapTimer {
	return &timer{when: when}
}

func TimerNextWhen(when, period, delta int64) int64 {
	t := timer{when: when, period: period}
	return t.nextWhen(delta)
}

func ScaleNanoseconds(ns, multiplier, divisor int64) int64 {
	return int64(scaleNanoseconds(ns, multiplier, divisor))
}

func ScaleNanosecondsFrequency(ns int64, frequency uint64) int64 {
	return int64(scaleNanosecondsFrequency(ns, frequency))
}

func (h *TimerHeap) Len() int {
	n := 0
	stack := []*timerNode{h.h.root}
	for len(stack) != 0 {
		tn := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if tn != nil {
			n++
			stack = append(stack, tn.left, tn.next)
		}
	}
	return n
}

func (h *TimerHeap) Push(t *HeapTimer, front bool) {
	h.h.push(&timerNode{timer: t}, front)
}

// Peek returns the timer that fires next, or nil.
func (h *TimerHeap) Peek() *HeapTimer {
	if n := h.h.peek(); n != nil {
		return n.timer
	}
	return nil
}

// Pop removes and returns the timer that fires next, or nil.
func (h *TimerHeap) Pop() *HeapTimer {
	if h.h.peek() == nil {
		return nil
	}
	return h.h.pop().timer
}

// Remove reports whether t was queued in this heap.
func (h *TimerHeap) Remove(t *HeapTimer) bool {
	return h.h.remove(t) != nil
}

// Queued reports whether t still links a heap node.
func Queued(t *HeapTimer) bool {
	return t.node != nil
}

// Check returns a description of the first broken heap invariant, or "".
func (h *TimerHeap) Check() string {
	msg := ""
	if h.h.root != nil && h.h.root.parent != nil {
		msg = "root has a parent"
	}
	// Visit the nodes in order.
	var prev *timerNode
	var stack []*timerNode
	for tn := h.h.root; tn != nil || len(stack) != 0; tn = tn.next {
		for ; tn != nil; tn = tn.left {
			stack = append(stack, tn)
		}
		tn = stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if tn.timer.node != tn {
			msg = "timer does not link its node"
		}
		if prev == nil && tn != h.h.first {
			msg = "first is not the first node"
		}
		if prev != nil && !prev.before(tn) {
			msg = "nodes out of order"
		}
		for _, child := range []*timerNode{tn.left, tn.next} {
			if child != nil && child.parent != tn {
				msg = "child does not link its parent"
			}
			if child != nil && child.prio > tn.prio {
				msg = "child has a higher prio than its parent"
			}
		}
		prev = tn
	}
	if prev == nil && h.h.first != nil {
		msg = "empty heap has a first node"
	}
	return msg
}

func Semacquire(sema *uint32) {
	semacquire(sema)
}

func Semrelease(sema *uint32) {
	semrelease(sema)
}

func SemNwait(sema *uint32) uint32 {
	return semroot(sema).nwait.Load()
}

func MapsGrow(m any, n int) {
	maps_grow(m, n)
}

func MapBucketBits(m any) uint8 {
	_, val := abi.DecomposeInterface(m)
	return (*hashmap)(val).bucketBits
}
