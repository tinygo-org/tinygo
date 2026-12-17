//go:build scheduler.tasks

package runtime

import (
	"internal/task"
	"runtime/interrupt"
)

var systemStack uintptr

// Implementation detail of the internal/task package.
// It needs to store the system stack pointer somewhere, and needs to know how
// many cores there are to do so. But it doesn't know the number of cores. Hence
// why this is implemented in the runtime.
func systemStackPtr() *uintptr {
	return &systemStack
}

var printLocked bool

// printlock keeps a print statement whole when a driver yields inside it, for
// example while it waits for room in a UART FIFO.
func printlock() {
	if interrupt.In() || task.OnSystemStack() {
		return
	}
	for printLocked {
		Gosched()
	}
	printLocked = true
}

func printunlock() {
	if interrupt.In() || task.OnSystemStack() {
		return
	}
	printLocked = false
}
