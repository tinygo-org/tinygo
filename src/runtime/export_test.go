package runtime

import "internal/abi"

// HeapTimer and TimerHeap expose the timer heap to the runtime_test package.
type HeapTimer = timer

type TimerHeap struct {
	h timerHeap
	n int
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
	return h.n
}

func (h *TimerHeap) Push(t *HeapTimer, front bool) {
	h.n++
	h.h.push(t, front)
}

// Peek returns the timer that fires next, or nil.
func (h *TimerHeap) Peek() *HeapTimer {
	return h.h.Peek()
}

// Pop removes and returns the timer that fires next, or nil.
func (h *TimerHeap) Pop() *HeapTimer {
	if h.h.Peek() == nil {
		return nil
	}
	h.n--
	return h.h.Pop()
}

// Remove reports whether t was queued in this heap.
func (h *TimerHeap) Remove(t *HeapTimer) bool {
	if !h.h.Remove(t) {
		return false
	}
	h.n--
	return true
}

// Queued reports whether t is in a heap.
func Queued(t *HeapTimer) bool {
	return t.Queued()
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
