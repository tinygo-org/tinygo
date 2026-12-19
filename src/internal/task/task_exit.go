//go:build scheduler.tasks || scheduler.asyncify || scheduler.cores

package task

import "sync/atomic"

var (
	mainTask           *Task
	liveTasks          atomic.Uint32
	mainExitedByGoexit atomic.Uint32
)

func addLiveTask(t *Task) {
	if mainTask == nil {
		mainTask = t
	}
	liveTasks.Add(1)
}

func NumGoroutine() int {
	return int(liveTasks.Load())
}

// Goexit exits the current task because runtime.Goexit was called.
func Goexit() {
	exit(true, nil)
}

// Exit exits the current task after its entry function returns.
func Exit() {
	exit(false, nil)
}

func CoroExit(next *Task) {
	exit(false, next)
}

func exit(goexit bool, next *Task) {
	t := Current()
	if hasReleasableStack {
		t.Exited = true
	}
	if next != nil {
		synctestTaskWake(next)
	}
	exitSynctest(t)
	remaining := liveTasks.Add(^uint32(0))
	if t == mainTask {
		if goexit {
			if remaining == 0 {
				runtimeFatal("all goroutines are asleep - deadlock!")
			}
			mainExitedByGoexit.Store(1)
		}
	} else if mainExitedByGoexit.Load() != 0 && remaining == 0 {
		runtimeFatal("all goroutines are asleep - deadlock!")
	}
	if next != nil {
		scheduleTaskNoWake(next)
	}

	// TODO: explicitly free the stack after switching back to the scheduler.
	Pause()
	runtimeFatal("unreachable")
}
