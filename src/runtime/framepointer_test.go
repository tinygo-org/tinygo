//go:build (darwin || linux) && !baremetal && (amd64 || arm64)

package runtime_test

import (
	"testing"
	"unsafe"
)

//export llvm.frameaddress.p0
func frameAddress(level uint32) unsafe.Pointer

var frameWant, frameGot uintptr

// TestRecoverFramePointer checks that a deferred function has the frame of its
// caller as the next frame record after a panic.
func TestRecoverFramePointer(t *testing.T) {
	recoverFrame()
	if frameGot != frameWant {
		t.Errorf("caller frame pointer = %#x, want %#x", frameGot, frameWant)
	}
}

//go:noinline
func recoverFrame() {
	frameWant = uintptr(frameAddress(0))
	defer recoverSavedFrame()
	panicInFrame(3)
}

//go:noinline
func recoverSavedFrame() {
	recover()
	frameGot = *(*uintptr)(frameAddress(0))
}

//go:noinline
func panicInFrame(n int) int {
	if n == 0 {
		panic("frame pointer")
	}
	return panicInFrame(n-1) + 1
}
