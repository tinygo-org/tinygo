package runtime

import (
	"internal/reflectlite"
	"math/bits"
	"sync/atomic"
	"unsafe"
)

//go:generate go run ../../tools/gen-critical-atomics -out ./atomics_critical.go

const Compiler = "tinygo"

// Unit for the 'ticks' and 'sleepTicks' functions.
//
// This is the native time unit for the given system. One timeUnit tick might be
// 1ns or 100ns on a desktop system, or 1/32768s on baremetal systems with a
// low-power RTC. Many other tick durations are possible.
//
// Conversion from time units to nanoseconds and back is done using
// ticksToNanoseconds and nanosecondsToTicks, which need to be implemented for
// each system as needed.
type timeUnit int64

// The multiplier and divisor must be positive, the multiplier must be smaller,
// and their product must fit in int64.
func scaleNanoseconds(ns, multiplier, divisor int64) timeUnit {
	return timeUnit(ns/divisor*multiplier + ns%divisor*multiplier/divisor)
}

func scaleNanosecondsFrequency(ns int64, frequency uint64) timeUnit {
	magnitude := uint64(ns)
	limit := uint64(1<<63 - 1)
	if ns < 0 {
		magnitude = -magnitude
		limit++
	}
	high, low := bits.Mul64(magnitude, frequency)
	result := limit
	// bits.Div64 panics when the high word is at least the divisor.
	if high < 1000000000 {
		scaled, _ := bits.Div64(high, low, 1000000000)
		if scaled < limit {
			result = scaled
		}
	}
	if ns < 0 {
		return timeUnit(-result)
	}
	return timeUnit(result)
}

func nanosecondsToTicksRoundUp(ns int64) timeUnit {
	ticks := nanosecondsToTicks(ns)
	if ticks < 1<<63-1 && ticksToNanoseconds(ticks) < ns {
		ticks++
	}
	return ticks
}

func nanosecondsToSleepTicks(ns int64) timeUnit {
	ticks := nanosecondsToTicksRoundUp(ns)
	// Add a tick when ticks are coarser than nanoseconds because ticks()
	// truncates the current tick.
	if ticks < 1<<63-1 && ticksToNanoseconds(1) > 1 {
		ticks++
	}
	return ticks
}

// The compiler will fill this with calls to the initialization function of each
// package.
func initAll()

//go:linkname callMain main.main
func callMain()

func GOMAXPROCS(n int) int {
	// Note: setting GOMAXPROCS is ignored.
	return 1
}

var goroot string // set by the builder

func gorootEnvEnabled() bool

func GOROOT() string {
	return goroot
}

// Copy size bytes from src to dst. The memory areas must not overlap.
// This function is implemented by the compiler as a call to a LLVM intrinsic
// like llvm.memcpy.p0.p0.i32(dst, src, size, false).
func memcpy(dst, src unsafe.Pointer, size uintptr)

// Copy size bytes from src to dst. The memory areas may overlap and will do the
// correct thing.
// This function is implemented by the compiler as a call to a LLVM intrinsic
// like llvm.memmove.p0.p0.i32(dst, src, size, false).
func memmove(dst, src unsafe.Pointer, size uintptr)

// Set the given number of bytes to zero.
// This function is implemented by the compiler as a call to a LLVM intrinsic
// like llvm.memset.p0.i32(ptr, 0, size, false).
func memzero(ptr unsafe.Pointer, size uintptr)

// Return the current stack pointer using the llvm.stacksave.p0 intrinsic.
// It is normally used together with llvm.stackrestore.p0 but also works to get
// the current stack pointer in a platform-independent way.
//
//export llvm.stacksave.p0
func stacksave() unsafe.Pointer

// Special LLVM intrinsic that returns the SP register on entry to the calling
// function.
//
//export llvm.sponentry.p0
func llvm_sponentry() unsafe.Pointer

//export strlen
func strlen(ptr unsafe.Pointer) uintptr

//export malloc
func malloc(size uintptr) unsafe.Pointer

// Return the address of an exported function.
// This is mainly useful to pass a function pointer without extra context
// parameter to C, for example.
func exportedFuncPtr(fn func()) uintptr

func nanotime() int64 {
	return ticksToNanoseconds(ticks())
}

//go:linkname syscall_Exit syscall.Exit
func syscall_Exit(code int) {
	exit(code)
}

// LockOSThread wires the calling goroutine to its current operating system thread.
// Stub for now
// Called by go1.18 standard library on windows, see https://github.com/golang/go/issues/49320
func LockOSThread() {
}

// UnlockOSThread undoes an earlier call to LockOSThread.
// Stub for now
func UnlockOSThread() {
}

// KeepAlive makes sure the value in the interface is alive until at least the
// point of the call.
func KeepAlive(x any)

type Cleanup struct {
	entry *cleanupEntry
}

func (c Cleanup) Stop() {
	if c.entry == nil {
		return
	}
	stopCleanup(c.entry)
}

func AddCleanup[T, S any](ptr *T, cleanup func(S), arg S) Cleanup {
	if ptr == nil {
		panic("runtime.AddCleanup: ptr is nil")
	}
	if argVal := reflectlite.ValueOf(arg); argVal.Kind() == reflectlite.Pointer || argVal.Kind() == reflectlite.UnsafePointer {
		if unsafe.Pointer(ptr) == *(*unsafe.Pointer)(unsafe.Pointer(&arg)) {
			panic("runtime.AddCleanup: ptr is equal to arg, cleanup will never run")
		}
	}
	return registerCleanup(unsafe.Pointer(ptr), func() {
		cleanup(arg)
	})
}

var godebugDefault string // set by the builder
var godebugStartup string
var godebugEmpty string
var godebugEnv atomic.Pointer[string]
var godebugUpdate atomic.Pointer[func(string, string)]

func godebugEnvEnabled() bool

//go:linkname godebug_setUpdate internal/godebug.setUpdate
func godebug_setUpdate(update func(string, string)) {
	if !godebugEnvEnabled() {
		return
	}
	// The 'update' function needs to be called whenever the GODEBUG environment
	// variable changes (for example, via os.Setenv).
	p := new(func(string, string))
	*p = update
	godebugUpdate.Store(p)
	godebugNotify()
}

func godebugSetEnv(value string) {
	p := new(string)
	*p = value
	godebugEnv.Store(p)
	godebugNotify()
}

func godebugUnsetEnv() {
	godebugEnv.Store(&godebugEmpty)
	godebugNotify()
}

func godebugNotify() {
	update := godebugUpdate.Load()
	if update == nil {
		return
	}
	env := godebugStartup
	if p := godebugEnv.Load(); p != nil {
		env = *p
	}
	(*update)(godebugDefault, env)
}

//go:linkname godebug_setNewIncNonDefault internal/godebug.setNewIncNonDefault
func godebug_setNewIncNonDefault(newIncNonDefault func(string) func()) {
	// Dummy function necessary in Go 1.21.
}

//go:linkname subtle_setDITEnabled crypto/subtle.setDITEnabled
func subtle_setDITEnabled() bool {
	return false
}

//go:linkname subtle_setDITDisabled crypto/subtle.setDITDisabled
func subtle_setDITDisabled() {}

// Write to the given file descriptor.
// This is called from internal/godebug starting with Go 1.21, and only seems to
// be called with the stderr file descriptor.
func write(fd uintptr, p unsafe.Pointer, n int32) int32 {
	if fd == 2 { // stderr
		// Convert to a string, because we know that p won't change during the
		// call to printstring.
		str := unsafe.String((*byte)(p), int(n))
		printstring(str)
		return n
	}
	return 0
}

// getAuxv is linknamed from golang.org/x/sys/cpu.
func getAuxv() []uintptr {
	return nil
}

// Called from cgo to obtain the errno value.
func cgo_errno() uintptr {
	return uintptr(*libc_errno_location())
}
