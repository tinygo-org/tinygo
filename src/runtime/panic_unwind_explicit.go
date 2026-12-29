//go:build tinygo.unwind.explicit

package runtime

//go:noheap
func startUnwind(frame *deferFrame) bool {
	frame.PanicState |= panicUnwinding
	setUnwindSignal(true)
	return true
}
