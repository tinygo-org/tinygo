//go:build tinygo.unwind.asyncify

package runtime

import (
	"internal/task"
	"unsafe"
)

//go:wasmimport asyncify stop_unwind
func asyncifyStopUnwindImport()

//go:noheap
func startUnwind(frame *deferFrame) bool {
	frame.PanicState |= panicUnwinding
	setUnwindSignal(true)
	task.PanicUnwind()
	return true
}

//go:noheap
func resetPanicUnwind() {
	task.ResetPanicUnwind()
}

//go:linkname setPanicRewindStackPointer tinygo_set_panic_rewind_stack_pointer
func setPanicRewindStackPointer(stackPointer unsafe.Pointer)
