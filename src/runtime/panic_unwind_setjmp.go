//go:build tinygo.unwind.setjmp

package runtime

//go:noheap
func startUnwind(frame *deferFrame) bool {
	if faultsPanic && frame.JumpPC == nil {
		// The compiler expected no panic here, so let the caller crash.
		return false
	}
	tinygo_longjmp(frame)
	return false
}

//go:noheap
func clearPanicReplay() {
}

func rewindPanic() bool {
	return false
}
