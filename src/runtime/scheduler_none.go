//go:build scheduler.none

package runtime

import (
	"internal/task"
	"runtime/interrupt"
)

const hasScheduler = false

// No goroutines are allowed, so there's no parallelism anywhere.
const hasParallelism = false

// Set to true after main.main returns.
var mainExited bool

// dummy flag, not used without scheduler
var schedulerExit bool

// run is called by the program entry point to execute the go program.
// With the "none" scheduler, init and the main function are invoked directly.
func run() {
	platformInit0()
	initRand()
	initHeap()
	initAll()
	platformInit1()
	callMain()
	mainExited = true
}

//go:linkname sleep time.Sleep
func sleep(duration int64) {
	if duration <= 0 {
		return
	}

	sleepTicks(nanosecondsToTicks(duration))
}

func deadlock() {
	// The only goroutine available is deadlocked.
	runtimeFatal("all goroutines are asleep - deadlock!")
}

func goexit() {
	deadlock()
}

func scheduleTask(t *task.Task) {
	// Pause() will panic, so this should not be reachable.
}

func scheduleTaskNoWake(t *task.Task) {
}

func Gosched() {
	// There are no other goroutines, so there's nothing to schedule.
}

// NumCPU returns the number of logical CPUs usable by the current process.
func NumCPU() int {
	return 1
}

func addTimer(tim *timerNode) {
	runtimePanic(errTimersUnsupported)
}

func reAddTimer(tn *timerNode, delta int64) {
	runtimePanic(errTimersUnsupported)
}

func removeTimer(tim *timer, stopFiring bool) *timerNode {
	runtimePanic(errTimersUnsupported)
	return nil
}

func schedulerRunQueue() *task.Queue {
	// This function is not actually used, it is only called when hasScheduler
	// is true.
	runtimeFatal("unreachable: no runqueue without a scheduler")
	return nil
}

func scheduler(returnAtDeadlock bool) {
	// The scheduler should never be run when using -scheduler=none. Meaning,
	// this code should be unreachable.
	runtimeFatal("unreachable: scheduler must not be called with the 'none' scheduler")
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
