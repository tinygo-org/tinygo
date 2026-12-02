//go:build tinygo.unwind.explicit || tinygo.unwind.asyncify

package runtime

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
