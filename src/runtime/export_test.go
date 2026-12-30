package runtime

func NanosecondsToTicksRoundUp(ns int64) int64 {
	return int64(nanosecondsToTicksRoundUp(ns))
}

func NanosecondsToSleepTicks(ns int64) int64 {
	return int64(nanosecondsToSleepTicks(ns))
}

func TicksToNanoseconds(ticks int64) int64 {
	return ticksToNanoseconds(timeUnit(ticks))
}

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
	return len(h.h.nodes)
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
	for i, n := range h.h.nodes {
		if n.index != i {
			return "node index does not match its position"
		}
		if n.timer.node != n {
			return "timer does not link its node"
		}
		if i > 0 {
			p := h.h.nodes[(i-1)/2]
			if n.timer.when < p.timer.when || n.timer.when == p.timer.when && n.seq < p.seq {
				return "heap property broken"
			}
		}
	}
	return ""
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
	_, val := decomposeAny(m)
	return (*hashmap)(val).bucketBits
}
