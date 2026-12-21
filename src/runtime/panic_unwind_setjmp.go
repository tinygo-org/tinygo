//go:build tinygo.unwind.setjmp

package runtime

// runFrameDefers unwinds to the frame, whose function then runs its deferred
// calls. They use no stack on top of the panic site, which keeps stacks bounded.
//
//go:noheap
func runFrameDefers(frame *deferFrame, message interface{}, state panicState) bool {
	if state&panicTrue != 0 {
		// Preserve a suspended Goexit so it can resume if this panic is
		// recovered.
		state |= frame.PanicState & panicGoexit
	}
	frame.PanicValue = message
	frame.PanicState = state
	tinygo_longjmp(frame)
	return false
}

// continueUnwind raises the panic again in the next frame if none of the
// deferred calls of this frame recovered it.
func continueUnwind(frame *deferFrame) {
	if frame.PanicState&panicTrue != 0 {
		panicOrGoexit(frame.PanicValue, panicTrue)
	}
}
