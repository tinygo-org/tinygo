//go:build scheduler.tasks || scheduler.asyncify

package runtime

// This file implements the TinyGo scheduler. This scheduler is a very simple
// cooperative round robin scheduler, with a runqueue that contains a linked
// list of goroutines (tasks) that should be run next, in order of when they
// were added to the queue (first-in, first-out). It also contains a sleep queue
// with sleeping goroutines in order of when they should be re-activated.
//
// The scheduler is used both for the asyncify based scheduler and for the task
// based scheduler. In both cases, the 'internal/task.Task' type is used to represent one
// goroutine.

import (
	"internal/task"
	"runtime/interrupt"
)

// On JavaScript, we can't do a blocking sleep. Instead we have to return and
// queue a new scheduler invocation using setTimeout.
const asyncScheduler = GOOS == "js"

const hasScheduler = true

// Concurrency is not parallelism. While the cooperative scheduler has
// concurrency, it does not have parallelism.
const hasParallelism = false

// Set to true after main.main returns.
var mainExited bool

// Set to true when the scheduler should exit after the next switch to the
// scheduler. This is a special case for //go:wasmexport.
var schedulerExit bool

// Queues used by the scheduler.
var (
	runqueue           task.Queue
	sleepQueue         *task.Task
	sleepQueueBaseTime timeUnit
	deadlockedTasks    task.Queue
)

// finalizerIdleGC runs pressure GC at safe points and enables asyncify stack cleanup.
// The first finalizer installs it so unused code can be removed.
var finalizerIdleGC func() bool

// deadlock is called when a goroutine cannot proceed any more, but is in theory
// not exited (so deferred calls won't run). This can happen for example in code
// like this, that blocks forever:
//
//	select{}
//
//go:noinline
func deadlock() {
	// Keep permanently blocked tasks reachable so their suspended stacks remain
	// GC roots, but never put them back on the runnable queue.
	current := task.Current()
	synctestTaskBlock(current)
	deadlockedTasks.Push(current)
	task.Pause()
	runtimeFatal("unreachable")
}

// exitGoroutine ends an asyncify task that returned from its function.
// Unlike deadlock, this task will not resume.
func exitGoroutine() {
	task.Exit()
	runtimeFatal("unreachable")
}

// wasmExportExit stops the scheduler after a //go:wasmexport function returns.
// It is not used when the scheduler is disabled.
func wasmExportExit() {
	schedulerExit = true
	if finalizerIdleGC != nil {
		task.MarkFinishing()
	}

	task.Pause()

	// TODO: we could cache the allocated stack so we don't have to keep
	// allocating a new stack on every //go:wasmexport call.
}

func goexit() {
	task.Goexit()
}

// Add this task to the end of the run queue.
func scheduleTask(t *task.Task) {
	synctestTaskWake(t)
	scheduleTaskNoWake(t)
}

func scheduleTaskNoWake(t *task.Task) {
	runqueue.Push(t)
}

func Gosched() {
	runqueue.Push(task.Current())
	task.Pause()
}

// NumCPU returns the number of logical CPUs usable by the current process.
func NumCPU() int {
	return 1
}

// Add this task to the sleep queue, assuming its state is set to sleeping.
func addSleepTask(t *task.Task, duration timeUnit) {
	if schedulerDebug {
		println("  set sleep:", t, duration)
		if t.Next != nil {
			runtimeFatal("runtime: addSleepTask: expected next task to be nil")
		}
	}
	now := ticks()
	if sleepQueue == nil {
		scheduleLog("  -> sleep new queue")

		// set new base time
		sleepQueueBaseTime = now
	}
	t.Data = uint64(duration + (now - sleepQueueBaseTime))

	// Add to sleep queue.
	q := &sleepQueue
	for ; *q != nil; q = &(*q).Next {
		if t.Data < (*q).Data {
			// this will finish earlier than the next - insert here
			break
		} else {
			// this will finish later - adjust delay
			t.Data -= (*q).Data
		}
	}
	if *q != nil {
		// cut delay time between this sleep task and the next
		(*q).Data -= t.Data
	}
	t.Next = *q
	*q = t
}

// addTimer adds the given timer node to the timer queue. It must not be in the
// queue already.
// This function is very similar to addSleepTask but for timerQueue instead of
// sleepQueue.
func addTimer(tim *timerNode) {
	mask := interrupt.Disable()
	timerQueueAdd(tim)
	interrupt.Restore(mask)
}

// reAddTimer finishes firing a timer. The cooperative scheduler runs timer
// callbacks to completion, so periodic timers can be re-added directly.
func reAddTimer(tn *timerNode, delta int64) {
	if tn.timer.period == 0 || tn.timer.stopped {
		releaseTimerNode(tn)
		return
	}
	tn.timer.when = tn.timer.nextWhen(delta)
	if tn.timer.isChan && tn.timer.blocked == 0 {
		tn.timer.pausedNode = tn
		return
	}
	addTimer(tn)
}

// removeTimer is the implementation of time.stopTimer. It removes a timer from
// the timer queue, returning it if the timer is present in the timer queue.
func removeTimer(tim *timer, stopFiring bool) *timerNode {
	mask := interrupt.Disable()
	n := timerQueueRemove(tim)
	interrupt.Restore(mask)
	return n
}

func schedulerRunQueue() *task.Queue {
	return &runqueue
}

// Run the scheduler until all tasks have finished.
// There are a few special cases:
//   - When returnAtDeadlock is true, it also returns when there are no more
//     runnable goroutines.
//   - When using the asyncify scheduler, it returns when it has to wait
//     (JavaScript uses setTimeout so the scheduler must return to the JS
//     environment).
func scheduler(returnAtDeadlock bool) {
	// Main scheduler loop.
	var now timeUnit
	for !mainExited {
		scheduleLog("")
		scheduleLog("  schedule")
		if sleepQueue != nil || timerQueuePeek() != nil {
			now = ticks()
		}

		// Add tasks that are done sleeping to the end of the runqueue so they
		// will be executed soon.
		if sleepQueue != nil && now-sleepQueueBaseTime >= timeUnit(sleepQueue.Data) {
			t := sleepQueue
			scheduleLogTask("  awake:", t)
			sleepQueueBaseTime += timeUnit(t.Data)
			sleepQueue = t.Next
			t.Next = nil
			runqueue.Push(t)
		}

		// Check for expired timers to trigger.
		if next := timerQueuePeek(); next != nil && now >= next.whenTicks() {
			scheduleLog("--- timer awoke")
			delay := ticksToNanoseconds(now - next.whenTicks())
			// Pop timer from queue.
			tn := timerQueuePop()
			// Run the callback stored in this timer node.
			tn.callback(tn, delay)
		}

		t := runqueue.Pop()
		if t == nil {
			// Run the pressure GC only when the scheduler is idle at the top level.
			// This batches completed work and avoids collections during allocation.
			if task.Current() == nil && finalizerIdleGC != nil && finalizerIdleGC() {
				continue
			}
			if sleepQueue == nil && timerQueuePeek() == nil {
				if returnAtDeadlock {
					return
				}
				if asyncScheduler {
					// JavaScript is treated specially, see below.
					return
				}
				prev := cpuLoadSwitch(cpuLoadIdle)
				waitForEvents()
				cpuLoadSwitch(prev)
				continue
			}

			var timeLeft timeUnit
			if sleepQueue != nil {
				timeLeft = timeUnit(sleepQueue.Data) - (now - sleepQueueBaseTime)
			}
			if next := timerQueuePeek(); next != nil {
				timeLeftForTimer := next.whenTicks() - now
				if sleepQueue == nil || timeLeftForTimer < timeLeft {
					timeLeft = timeLeftForTimer
				}
			}

			if schedulerDebug {
				println("  sleeping...", sleepQueue, uint(timeLeft))
				for t := sleepQueue; t != nil; t = t.Next {
					println("    task sleeping:", t, timeUnit(t.Data))
				}
				if timerQueue != nil {
					for _, tim := range timerQueue.nodes {
						println("---   timer waiting:", tim, tim.whenTicks())
					}
				}
			}
			if timeLeft > 0 {
				prev := cpuLoadSwitch(cpuLoadIdle)
				sleepTicks(timeLeft)
				cpuLoadSwitch(prev)
				if asyncScheduler {
					// The sleepTicks function above only sets a timeout at
					// which point the scheduler will be called again. It does
					// not really sleep. So instead of sleeping, we return and
					// expect to be called again.
					break
				}
			}
			continue
		}

		// Run the given task.
		scheduleLogTask("  run:", t)
		cpuLoadResume(t)
		t.Resume()
		cpuLoadSwitch(cpuLoadSched)

		// The last call to Resume() was a signal to stop the scheduler since a
		// //go:wasmexport function returned.
		if GOARCH == "wasm" && schedulerExit {
			schedulerExit = false // reset the signal
			if task.Current() == nil {
				if finalizerIdleGC != nil {
					finalizerIdleGC()
				}
				// Return from an export at the top level before unrelated goroutines run.
				// A nested export returns to its active outer scheduler.
				if asyncScheduler && (!runqueue.Empty() || sleepQueue != nil || timerQueuePeek() != nil) {
					sleepTicks(0)
				}
			}
			return
		}
	}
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
	addSleepTask(task.Current(), nanosecondsToTicks(duration))
	task.Pause()
}

// run is called by the program entry point to execute the go program.
// With a scheduler, init and the main function are invoked in a goroutine before starting the scheduler.
func run() {
	platformInit0()
	initRand()
	initHeap()
	go func() {
		initAll()
		platformInit1()
		callMain()
		mainExited = true
	}()
	scheduler(false)
}

func lockAtomics() interrupt.State {
	return interrupt.Disable()
}

func unlockAtomics(mask interrupt.State) {
	interrupt.Restore(mask)
}

func lockTimers() interrupt.State {
	return interrupt.Disable()
}

func unlockTimers(mask interrupt.State) {
	interrupt.Restore(mask)
}

//go:attribute writes-console-only
func printlock() {
	// nothing to do
}

//go:attribute writes-console-only
func printunlock() {
	// nothing to do
}
