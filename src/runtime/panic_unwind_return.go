//go:build tinygo.unwind.explicit || tinygo.unwind.asyncify

package runtime

import (
	"internal/task"
	"unsafe"
)

// runFrameDefers runs the deferred calls of every frame at the panic site.
// Only a recover starts an unwind, to the frame that recovered.
//
//go:noheap
func runFrameDefers(frame *deferFrame, message interface{}, state panicState) bool {
	t := task.Current()
	for frame != nil {
		if state&panicTrue != 0 {
			// Preserve a suspended Goexit so it can resume if this panic is
			// recovered.
			state |= frame.PanicState & panicGoexit
		}
		frame.PanicValue = message
		frame.PanicState = state
		frame.RunDefers(frame)
		if state&panicTrue != 0 && frame.PanicState&panicTrue == 0 {
			return startUnwind(frame)
		}
		frame = frame.Previous
		t.DeferFrame = unsafe.Pointer(frame)
	}
	return false
}

// A frame that did not recover is never returned to.
func continueUnwind(frame *deferFrame) {
}

func unwindPending() bool {
	return getUnwindSignal()
}

func clearUnwind() {
	setUnwindSignal(false)
	frame := currentDeferFrame()
	if frame != nil {
		frame.PanicState &^= panicUnwinding
	}
}
