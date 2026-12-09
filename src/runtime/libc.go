//go:build baremetal

package runtime

import "unsafe"

//export malloc
func libc_malloc(size uintptr) unsafe.Pointer {
	// Note: this zeroes the returned buffer which is not necessary.
	// The same goes for bytealg.MakeNoZero.
	return allocManual(size)
}

//export calloc
func libc_calloc(nmemb, size uintptr) unsafe.Pointer {
	if size != 0 && nmemb > ^uintptr(0)/size {
		return nil
	}
	return libc_malloc(nmemb * size)
}

//export free
func libc_free(ptr unsafe.Pointer) {
	freeManual(ptr)
}

//export runtime_putchar
func runtime_putchar(c byte) {
	putchar(c)
}

// Picolibc is not configured to define its own errno value, instead it calls
// __errno_location.
// TODO: a global works well enough for now (same as errno on Linux with
// -scheduler=tasks), but this should ideally be a thread-local variable stored
// in task.Task.
// Especially when we add multicore support for microcontrollers.
var errno int32

//export __errno_location
func libc_errno_location() *int32 {
	return &errno
}
