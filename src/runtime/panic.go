package runtime

import (
	"internal/task"
	"runtime/interrupt"
	"sync/atomic"
	"tinygo"
	"unsafe"
)

// panicPrinting prevents re-entrant panic or fatal output from recursing
// through serial drivers.
var panicPrinting atomic.Bool

// panicTask is the current goroutine when the message starts. It is nil if there is none or hasScheduler is false.
var panicTask *task.Task

func startPanicPrinting() {
	if !panicPrinting.CompareAndSwap(false, true) {
		abort()
	}
	// With the threads scheduler, task.Current fails in a thread that C started.
	if hasScheduler {
		panicTask = task.Current()
	}
}

// inPanicMessage reports whether the current goroutine prints a panic message.
func inPanicMessage() bool {
	return task.Current() == panicTask && panicPrinting.Load()
}

// trap is a compiler hint that this function cannot be executed. It is
// translated into either a trap instruction or a call to abort().
//
//export llvm.trap
func trap()

// Inline assembly stub. It is essentially C longjmp but modified a bit for the
// purposes of TinyGo. It restores the stack pointer and jumps to the given pc.
//
//export tinygo_longjmp
func tinygo_longjmp(frame *deferFrame)

// Compiler intrinsic.
// Reports whether recover and Goexit unwinding are supported.
func supportsRecover() bool

// Compile intrinsic.
// Returns which strategy is used. This is usually "print" but can be changed
// using the -panic= compiler flag.
func panicStrategy() uint8

// DeferFrame is a stack allocated object that stores information for the
// current "defer frame", which is used in functions that use the `defer`
// keyword.
// The compiler knows about the JumpPC struct offset and the DeferPtr field
// index, so they should not be moved without also updating compiler/defer.go.
type deferFrame struct {
	JumpSP     unsafe.Pointer                 // stack pointer to return to
	JumpPC     unsafe.Pointer                 // pc to return to
	ExtraRegs  [deferExtraRegs]unsafe.Pointer // extra registers (depending on the architecture)
	Previous   *deferFrame                    // previous recover buffer pointer
	PanicState panicState                     // panic/Goexit and unwind state
	PanicValue any                            // panic value, might be nil for panic(nil) for example
	DeferPtr   unsafe.Pointer                 // head of the stack-allocated defer list
}

type panicState uint8

const (
	panicTrue panicState = 1 << iota
	panicGoexit
	panicUnwinding
)

// Builtin function panic(msg), used as a compiler intrinsic.
func _panic(message any) {
	clearPanicReplay()
	panicOrGoexit(message, panicTrue)
}

//go:noheap
func startPanicUnwind(message any, state panicState) bool {
	// Note: recover is not supported inside interrupts.
	// (This could be supported, like defer, but we currently don't).
	if !supportsRecover() || interrupt.In() {
		return false
	}
	frame := currentDeferFrame()
	if frame == nil {
		return false
	}
	if state&panicTrue != 0 {
		// Preserve a suspended Goexit so it can resume if this panic is
		// recovered.
		state |= frame.PanicState & panicGoexit
	}
	frame.PanicValue = message
	frame.PanicState = state
	return startUnwind(frame)
}

func panicOrGoexit(message any, panicking panicState) {
	// Goexit must run deferred calls regardless of the panic strategy.
	if panicking != panicGoexit && panicStrategy() == tinygo.PanicStrategyTrap {
		trap()
	}
	if startPanicUnwind(message, panicking) {
		return
	}
	if panicking == panicGoexit {
		// Call to Goexit() instead of a panic.
		// Exit the goroutine instead of printing a panic message.
		goexit()
	}
	printPanic(message)
}

//go:noinline
func printPanic(message any) {
	startPanicPrinting()
	printstring("panic: ")
	printitf(message)
	printnl()
	// Reconstruct the original Wasm frames before trapping so the host can
	// report the panic site instead of only the final defer frame.
	if rewindPanic() {
		return
	}
	abort()
}

// Cause a recoverable runtime panic.
func runtimePanic(err Error) {
	// As long as this function is inlined, llvm.returnaddress(0) will return
	// something sensible.
	runtimePanicAt(returnAddress(0), err)
}

// runtimeFatal terminates for runtime failures that cannot safely be
// recovered, such as exhausting the heap.
//
//go:noinline
func runtimeFatal(msg string) {
	if panicStrategy() == tinygo.PanicStrategyTrap {
		trap()
	}
	startPanicPrinting()
	printstring("fatal error: ")
	printstring(msg)
	printnl()
	abort()
}

//go:noheap
func runtimePanicAt(addr unsafe.Pointer, err Error) {
	clearPanicReplay()
	if panicStrategy() == tinygo.PanicStrategyTrap {
		trap()
	}
	// Use the normal panic mechanism so that this runtime error
	// can be recovered with recover().
	if startPanicUnwind(err, panicTrue) {
		return
	}
	printRuntimePanic(addr, err)
}

//go:noinline
//go:noheap
func printRuntimePanic(addr unsafe.Pointer, err Error) {
	startPanicPrinting()
	printstring("panic: ")
	printstring(err.Error())
	if hasReturnAddr {
		printstring(" at ")
		printptr(uintptr(addr) - callInstSize)
	}
	printnl()
	abort()
}

func runtimePanicSchedulerDisabled() {
	runtimePanicAt(returnAddress(0), errSchedulerDisabled)
}

func currentDeferFrame() *deferFrame {
	currentTask := task.Current()
	if currentTask == nil {
		return nil
	}
	return (*deferFrame)(currentTask.DeferFrame)
}

// Called at the start of a function that includes a deferred call.
// It gets passed in the stack-allocated defer frame and configures it.
// Note that the frame is not zeroed yet, so we need to initialize all values
// that will be used.
func setupDeferFrame(frame *deferFrame, jumpSP unsafe.Pointer) {
	if interrupt.In() {
		// Defer is not currently allowed in interrupts.
		// We could add support for this, but since defer might also allocate
		// (especially in loops) it might not be a good idea anyway.
		runtimeFatal("defer in interrupt")
	}
	currentTask := task.Current()
	frame.Previous = (*deferFrame)(currentTask.DeferFrame)
	frame.JumpSP = jumpSP
	frame.PanicState = 0
	frame.DeferPtr = nil
	currentTask.DeferFrame = unsafe.Pointer(frame)
}

// Called right before the return instruction. It pops the defer frame from the
// linked list of defer frames. It also re-raises a panic if the goroutine is
// still panicking.
func destroyDeferFrame(frame *deferFrame) {
	task.Current().DeferFrame = unsafe.Pointer(frame.Previous)
	if frame.PanicState&panicTrue != 0 {
		// We're still panicking!
		// Re-raise the panic now.
		panicOrGoexit(frame.PanicValue, panicTrue)
	}
	if frame.PanicState&panicGoexit != 0 {
		// A deferred function panicked during Goexit, and that panic was
		// recovered. Continue the original Goexit instead of returning.
		panicOrGoexit(nil, panicGoexit)
	}
}

// _recover is the built-in recover() function. It tries to recover a currently
// panicking goroutine.
// useParentFrame is set when the caller of runtime._recover has a defer frame
// itself. In that case, recover() shouldn't check that frame but one frame up.
//
// TODO: Go only allows recover() to succeed when called directly from a
// deferred function, not from a sub-call (e.g. defer func() { sub() }() where
// sub() calls recover()). The Go compiler enforces this by walking the stack
// to count frames between gorecover and gopanic. TinyGo currently does not
// have a stack unwinder, so this restriction is not enforced at runtime.
// Functions calling recover() are marked noinline to prevent the most common
// case (inlined sub-call), but non-inlined sub-calls can still incorrectly
// recover. Fixing this properly requires either frame pointer support or a
// lightweight stack unwinder.
func _recover(useParentFrame bool) any {
	if !supportsRecover() || interrupt.In() {
		// Either we're compiling without stack unwinding support, or we're
		// inside an interrupt where panic/recover is not supported. Either way,
		// panic() won't unwind to a deferred function.
		return nil
	}
	frame := (*deferFrame)(task.Current().DeferFrame)
	if useParentFrame {
		// Don't recover panic from the current frame (which can't be panicking
		// already), but instead from the previous frame.
		frame = frame.Previous
	}
	if frame != nil && frame.PanicState&(panicTrue|panicGoexit) != 0 {
		if frame.PanicState&panicTrue == 0 {
			// Special value that indicates we're exiting the goroutine using
			// Goexit(). Therefore, make this recover call a no-op.
			return nil
		}
		// Only the first call to recover returns the panic value. It also stops
		// the panicking sequence, hence setting panicking to false.
		frame.PanicState &^= panicTrue
		clearPanicReplay()
		return frame.PanicValue
	}
	// Not panicking, so return a nil interface.
	return nil
}

// Panic when trying to dereference a nil pointer.
//
//go:noinline
//go:noheap
func nilPanic() {
	runtimePanicAt(returnAddress(0), errNilPointer)
}

// Panic when trying to add an entry to a nil map
//
//go:noinline
//go:noheap
func nilMapPanic() {
	runtimePanicAt(returnAddress(0), errNilMap)
}

// Panic when trying to access an array or slice out of bounds.
//
//go:noinline
//go:noheap
func lookupPanic() {
	runtimePanicAt(returnAddress(0), errIndexOutOfRange)
}

// Panic when trying to slice a slice out of bounds.
//
//go:noinline
//go:noheap
func slicePanic() {
	runtimePanicAt(returnAddress(0), errSliceOutOfRange)
}

// Panic when trying to convert a slice to an array pointer (Go 1.17+) and the
// slice is shorter than the array.
//
//go:noinline
//go:noheap
func sliceToArrayPointerPanic() {
	runtimePanicAt(returnAddress(0), errSliceToArray)
}

// Panic when calling unsafe.Slice() (Go 1.17+) or unsafe.String() (Go 1.20+)
// with a len that's too large (which includes if the ptr is nil and len is
// nonzero).
//
//go:noinline
//go:noheap
func unsafeSlicePanic() {
	runtimePanicAt(returnAddress(0), errUnsafeSliceLength)
}

// Panic when trying to create a new channel that is too big.
//
//go:noinline
//go:noheap
func chanMakePanic() {
	runtimePanicAt(returnAddress(0), errChannelTooBig)
}

// Panic when a shift value is negative.
//
//go:noinline
//go:noheap
func negativeShiftPanic() {
	runtimePanicAt(returnAddress(0), errNegativeShift)
}

// Panic when there is a divide by zero.
//
//go:noinline
//go:noheap
func divideByZeroPanic() {
	runtimePanicAt(returnAddress(0), errDivideByZero)
}

//go:linkname fips_fatal crypto/internal/fips140.fatal
func fips_fatal(msg string) {
	runtimeFatal(msg)
}
