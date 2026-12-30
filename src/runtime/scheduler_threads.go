//go:build scheduler.threads

package runtime

import (
	"internal/task"
	"runtime/interrupt"
)

const hasScheduler = false // not using the cooperative scheduler

// We use threads, so yes there is parallelism.
const hasParallelism = true

var (
	timerQueueLock    task.PMutex
	timerQueueStarted bool
	timerFutex        task.Futex
)

// Because we just use OS threads, we don't need to do anything special here. We
// can just initialize everything and run main.main on the main thread.
func run() {
	initRand()
	initHeap()
	task.Init(stackTop)
	initAll()
	callMain()
}

// Pause the current task for a given time.
//
//go:linkname sleep time.Sleep
func sleep(duration int64) {
	if duration <= 0 {
		return
	}
	if synctestSleep(duration) {
		return
	}

	sleepTicks(nanosecondsToSleepTicks(duration))
}

func deadlock() {
	synctestTaskBlock(task.Current())
	task.Pause()
}

func goexit() {
	task.Goexit()
}

func scheduleTask(t *task.Task) {
	synctestTaskWake(t)
	scheduleTaskNoWake(t)
}

func scheduleTaskNoWake(t *task.Task) {
	t.Resume()
}

func Gosched() {
	// Each goroutine runs in a thread, so yield the thread to let other
	// goroutines make progress.
	task.Yield()
}

// NumCPU returns the number of logical CPUs usable by the current process.
func NumCPU() int {
	return task.NumCPU()
}

// Separate goroutine (thread) that runs timer callbacks when they expire.
func timerRunner() {
	current := task.Current()
	if taskSynctestBubble(current) != nil {
		synctestTaskExited(current)
		current.SynctestBubble = nil
	}
	for {
		timerQueueLock.Lock()

		next := timerQueuePeek()
		if next == nil {
			// No timer in the queue, so wait until one becomes available.
			val := timerFutex.Load()
			timerQueueLock.Unlock()
			timerFutex.Wait(val)
			continue
		}

		now := ticks()
		if now < next.whenTicks() {
			// There is a timer in the queue, but we need to wait until it
			// expires.
			// Using a futex, so that the wait is exited early when adding a new
			// (sooner-to-expire) timer.
			val := timerFutex.Load()
			timeout := ticksToNanoseconds(next.whenTicks() - now)
			timerQueueLock.Unlock()
			timerFutex.WaitUntil(val, uint64(timeout))
			continue
		}

		// Pop timer from queue.
		tn := timerQueuePop()
		delay := ticksToNanoseconds(now - tn.whenTicks())

		// Mark the timer as firing, so that a concurrent Stop or Reset (via
		// removeTimer) can prevent a periodic timer from re-adding itself in its
		// callback below.
		firingTimersAdd(tn)

		timerQueueLock.Unlock()

		// Run the callback stored in this timer node.
		tn.callback(tn, delay)
	}
}

func addTimer(tim *timerNode) {
	timerQueueLock.Lock()

	if !timerQueueStarted {
		timerQueueStarted = true
		go timerRunner()
	}

	timerQueueAdd(tim)

	timerFutex.Add(1)
	timerFutex.Wake()

	timerQueueLock.Unlock()
}

// reAddTimer finishes firing a timer. It re-adds periodic timers unless they
// were stopped or reset while the callback was running.
func reAddTimer(tn *timerNode, delta int64) {
	timerQueueLock.Lock()

	// Remove the timer from the firing list before re-adding it to the queue,
	// so that another core popping it off the queue can't insert it into the
	// firing list a second time (which would corrupt the list).
	firingTimersRemove(tn)

	if tn.stopped || tn.timer.stopped {
		// The timer was stopped or reset while its callback was running. Don't
		// re-add it: a stopped ticker must stay stopped, and a reset ticker has
		// already been re-added by resetTimer.
		freeTimerNode(tn)
		timerQueueLock.Unlock()
		return
	}
	if tn.timer.period == 0 {
		freeTimerNode(tn)
		timerQueueLock.Unlock()
		return
	}

	tn.timer.when = tn.timer.nextWhen(delta)
	if tn.timer.isChan && tn.timer.blocked == 0 {
		tn.timer.pausedNode = tn
		timerQueueLock.Unlock()
		return
	}
	timerQueueAdd(tn)

	timerFutex.Add(1)
	timerFutex.Wake()

	timerQueueLock.Unlock()
}

func removeTimer(tim *timer, stopFiring bool) *timerNode {
	timerQueueLock.Lock()
	n := timerQueueRemove(tim)
	if n == nil && stopFiring {
		// The timer wasn't in the queue. It might be running its callback right
		// now; if so, mark it stopped so it won't be re-added.
		firingTimerStop(tim)
	}
	timerQueueLock.Unlock()
	return n
}

func schedulerRunQueue() *task.Queue {
	// This function is not actually used, it is only called when hasScheduler
	// is true. So we can just return nil here.
	return nil
}

func runqueueForGC() *task.Queue {
	// There is only a runqueue when using the cooperative scheduler.
	return nil
}

// Lock to make sure print calls do not interleave.
var printLock task.Mutex

//go:attribute writes-console-only
func printlock() {
	printLock.Lock()
}

//go:attribute writes-console-only
func printunlock() {
	printLock.Unlock()
}

// The atomics lock isn't used as a lock for actual atomics. It is used inside
// internal/task.Stack and internal/task.Queue to make sure their operations are
// actually atomic. (This might not actually be needed, since the use in
// sync.Cond doesn't need atomicity).

var atomicsLock task.Mutex

func lockAtomics() interrupt.State {
	atomicsLock.Lock()
	return 0
}

func unlockAtomics(mask interrupt.State) {
	atomicsLock.Unlock()
}

// lockTimers takes the timer queue lock, which also guards the timer node
// free list.
func lockTimers() interrupt.State {
	timerQueueLock.Lock()
	return 0
}

func unlockTimers(mask interrupt.State) {
	timerQueueLock.Unlock()
}
