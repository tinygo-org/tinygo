package runtime

import (
	"internal/task"
	"unsafe"
)

var timerChannelsEnabled task.Uint32

// This is the timer that's used internally inside the runtime.
type timer struct {
	lock timerLock

	// When to call the timer, and the interval for the ticker.
	when   int64
	period int64

	// Callback from the time package.
	f   func(arg any, seq uintptr, delta int64)
	arg any

	synctest           *synctestBubble
	blocked            uint32
	isChan             bool
	stopped            bool
	suppressedCallback bool

	// paused is set for an active channel timer that no receiver waits for.
	paused bool

	// The fields below are protected by the lock of the timer queue, or by the
	// bubble lock for synctest timers.

	// queued is set while the timer is in a heap. firing is set while the
	// callback of the current gen runs.
	queued, firing bool

	// gen changes when the timer is queued, or stopped while firing. Once the timer
	// is shared, writes need both timer.lock and the queue lock, reads need either.
	gen uint32

	// prio is random and keeps the heap balanced.
	prio uint32

	// seq breaks ties between equal deadlines.
	seq                int64
	left, next, parent *timer

	// callback runs the expired timer. It is called without the queue lock.
	callback func(t *timer, delta int64, gen uint32)
}

func (tim *timer) callCallback(delta int64) {
	tim.f(tim.arg, 0, delta)
}

func (tim *timer) nextWhen(delta int64) int64 {
	next := tim.when + tim.period*(1+delta/tim.period)
	if next < 0 {
		return 1<<63 - 1
	}
	return next
}

//go:linkname newTimer time.newTimer
func newTimer(when, period int64, f func(arg any, seq uintptr, delta int64), arg any, c unsafe.Pointer) *timeTimer {
	bubble := currentSynctestBubble()
	tim := &timeTimer{
		c: c,
		timer: timer{
			when:     when,
			period:   period,
			f:        f,
			arg:      arg,
			synctest: bubble,
			isChan:   c != nil,
		},
	}
	tim.markInitialized()
	if c != nil {
		timerChannelsEnabled.Store(1)
		(*channel)(c).timer = &tim.timer
	}
	scheduleLog("new timer")
	tim.timer.callback = timerCallback
	if c != nil && (hasScheduler || hasParallelism) {
		tim.timer.paused = true
	} else if bubble != nil {
		bubble.addTimer(&tim.timer)
	} else {
		addTimer(&tim.timer)
	}
	return tim
}

//go:linkname stopTimer time.stopTimer
func stopTimer(tim *timeTimer) bool {
	if tim.timer.synctest != nil {
		tim.timer.synctest.checkTimerAccess("stop")
	}
	tim.timer.lock.Lock()
	tim.timer.suppressedCallback = false
	tim.timer.stopped = true
	removed := tim.timer.remove(true) || tim.timer.paused
	tim.timer.paused = false
	drained := timerChanDrain(tim.c)
	suppressed := tim.timer.suppressedCallback
	tim.timer.lock.Unlock()
	return removed || drained || suppressed
}

//go:linkname resetTimer time.resetTimer
func resetTimer(t *timeTimer, when, period int64) bool {
	if t.timer.synctest != nil {
		t.timer.synctest.checkTimerAccess("reset")
	}
	t.timer.lock.Lock()
	t.timer.suppressedCallback = false
	removed := t.timer.remove(true) || t.timer.paused
	t.timer.paused = false
	drained := timerChanDrain(t.c)
	suppressed := t.timer.suppressedCallback
	t.timer.when = when
	t.timer.period = period
	t.timer.stopped = false
	var runNow bool
	if t.timer.isChan && t.timer.blocked == 0 {
		t.timer.paused = true
	} else if t.timer.synctest != nil {
		runNow = t.timer.synctest.queueTimer(&t.timer)
	} else {
		addTimer(&t.timer)
	}
	gen := t.timer.gen
	t.timer.lock.Unlock()
	if runNow {
		t.timer.callback(&t.timer, 0, gen)
	}
	return removed || drained || suppressed
}

// remove removes t from its queue and reports whether it was queued. With
// stopFiring it also prevents a running callback from queueing t again.
func (t *timer) remove(stopFiring bool) bool {
	if t.synctest != nil {
		return t.synctest.removeTimer(t, stopFiring)
	}
	return removeTimer(t, stopFiring)
}

func timerChanRun(tim *timer) {
	if timerChannelsEnabled.Load() == 0 || tim == nil {
		return
	}
	tim.lock.Lock()
	if !tim.paused || tim.stopped {
		tim.lock.Unlock()
		return
	}
	now := nanotime()
	if tim.synctest != nil {
		now = tim.synctest.time()
	}
	if now >= tim.when {
		var current *task.Task
		var bubble unsafe.Pointer
		if synctestIsEnabled() {
			current = task.Current()
			bubble = current.SynctestBubble
			current.SynctestBubble = unsafe.Pointer(tim.synctest)
		}
		tim.callCallback(now - tim.when)
		if current != nil {
			current.SynctestBubble = bubble
		}
		if tim.period != 0 {
			tim.when = tim.nextWhen(now - tim.when)
		} else {
			tim.paused = false
		}
	}
	tim.lock.Unlock()
}

func timerChanBlock(tim *timer) {
	if timerChannelsEnabled.Load() == 0 || tim == nil {
		return
	}
	tim.lock.Lock()
	tim.blocked++
	var runNow bool
	if tim.paused && !tim.stopped {
		tim.paused = false
		if tim.synctest != nil {
			runNow = tim.synctest.queueTimer(tim)
		} else {
			addTimer(tim)
		}
	}
	gen := tim.gen
	tim.lock.Unlock()
	if runNow {
		tim.callback(tim, 0, gen)
	}
}

func timerChanUnblock(tim *timer) {
	if timerChannelsEnabled.Load() == 0 || tim == nil {
		return
	}
	tim.lock.Lock()
	if tim.blocked == 0 {
		runtimeFatal("timer channel receive count underflow")
	}
	tim.blocked--
	if tim.blocked == 0 {
		if tim.remove(false) {
			tim.paused = true
		}
	}
	tim.lock.Unlock()
}

//go:linkname time_runtimeNano time.runtimeNano
func time_runtimeNano() int64 {
	if bubble := currentSynctestBubble(); bubble != nil {
		return bubble.time()
	}
	return nanotime()
}

//go:linkname time_runtimeNow time.runtimeNow
func time_runtimeNow() (sec int64, nsec int32, mono int64) {
	if bubble := currentSynctestBubble(); bubble != nil {
		now := bubble.time()
		return now / 1e9, int32(now % 1e9), 0
	}
	return now()
}

// whenTicks returns the (absolute) time when this timer should trigger next.
func (t *timer) whenTicks() timeUnit {
	return nanosecondsToTicks(t.when)
}

// timerCallback is called when a timer expires. It makes sure to call the
// callback in the time package and to re-add the timer to the queue if this is
// a ticker (repeating timer).
// This is intentionally used as a callback and not a direct call (even though a
// direct call would be trivial), because otherwise a circular dependency
// between scheduler, addTimer and timerQueue would form. Such a circular
// dependency causes timerQueue not to get optimized away.
// If timerQueue doesn't get optimized away, small programs (that don't call
// time.NewTimer etc) would still pay the cost of these timers.
func timerCallback(tim *timer, delta int64, gen uint32) {
	tim.lock.Lock()

	// Run timer function (implemented in the time package).
	// The seq parameter to the f function is not used in the time
	// package so is left zero.
	if tim.isChan {
		if tim.gen == gen {
			tim.callCallback(delta)
		}
	} else {
		tim.lock.Unlock()
		tim.callCallback(delta)
		tim.lock.Lock()
	}

	// Finish firing the timer and re-add it if it is periodic.
	if tim.synctest != nil {
		tim.synctest.finishTimer(tim, gen)
	} else {
		reAddTimer(tim, delta, gen)
	}
	tim.lock.Unlock()
}

//go:linkname time_runtimeIsBubbled time.runtimeIsBubbled
func time_runtimeIsBubbled() bool {
	return currentSynctestBubble() != nil
}
