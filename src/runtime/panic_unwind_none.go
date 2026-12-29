//go:build tinygo.unwind.none

package runtime

//go:noheap
func runFrameDefers(frame *deferFrame, message any, state panicState) bool {
	return false
}

func continueUnwind(frame *deferFrame) {
}
