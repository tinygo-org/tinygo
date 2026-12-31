package runtime_test

import (
	"runtime"
	"sync/atomic"
	"testing"
	"unsafe"
)

func TestPinner(t *testing.T) {
	var p runtime.Pinner
	p.Unpin()

	x := new(int)
	p.Pin(x)
	p.Pin(unsafe.Pointer(x))
	p.Pin((*int)(nil))
	p.Pin(unsafe.Pointer(nil))
	p.Unpin()

	// Reuse after Unpin.
	p.Pin(x)
	p.Unpin()
}

func TestPinnerPanics(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  any
		want string
	}{
		{"nil", nil, "runtime.Pinner: argument is nil"},
		{"int", 42, "runtime.Pinner: argument is not a pointer: int"},
		{"string", "abc", "runtime.Pinner: argument is not a pointer: string"},
		{"slice", []int{1}, "runtime.Pinner: argument is not a pointer: slice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				err, ok := recover().(error)
				if !ok || err.Error() != tc.want {
					t.Fatalf("Pin(%v) panicked with %v, want %q", tc.arg, err, tc.want)
				}
			}()
			var p runtime.Pinner
			p.Pin(tc.arg)
		})
	}
}

type selfPinned struct {
	p   runtime.Pinner
	buf [16]uintptr
}

var selfPinnedFreed atomic.Int32

//go:noinline
func pinSelf() {
	x := new(selfPinned)
	x.p.Pin(x)
	runtime.SetFinalizer(x, func(*selfPinned) { selfPinnedFreed.Add(1) })
}

// An object holding the Pinner that pins it must stay alive until Unpin.
func TestPinnerSelfReference(t *testing.T) {
	for range 64 {
		pinSelf()
	}
	for range 10 {
		runtime.GC()
		runtime.Gosched()
	}
	if n := selfPinnedFreed.Load(); n != 0 {
		t.Errorf("%d pinned objects were freed", n)
	}
}
