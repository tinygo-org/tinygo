//go:build tinygo.unwind.setjmp

package runtime

//go:noheap
func startUnwind(frame *deferFrame) bool {
	tinygo_longjmp(frame)
	return false
}

//go:noheap
func clearPanicReplay() {
}

func rewindPanic() bool {
	return false
}
