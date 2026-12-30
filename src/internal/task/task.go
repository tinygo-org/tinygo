package task

import (
	"unsafe"
)

// Task is a state of goroutine for scheduling purposes.
type Task struct {
	// Next is a field which can be used to make a linked list of tasks.
	Next *Task

	// Data is a field which can be used for storing state information.
	Data uint64

	// gcData holds data for the GC.
	gcData gcData

	// shadowData holds the shadow stack chain of the heap profiler.
	shadowData shadowData

	// state is the underlying running state of the task.
	state state

	// This is needed for some crypto packages.
	FipsIndicator  uint8
	FipsOnlyBypass bool

	// State of the goroutine: running, paused, or must-resume-next-pause.
	// This extra field doesn't increase memory usage on 32-bit CPUs and above,
	// since it falls into the padding of the FipsIndicator bit above.
	RunState uint8

	// Exited is set after a task with a releasable stack has finished.
	Exited bool

	// SynctestBlocked is set while this task is durably blocked.
	SynctestBlocked bool

	// Affinity is the assigned core used by the cores scheduler.
	// It fits in the padding before DeferFrame, and is empty for other schedulers.
	Affinity Affinity

	// Workload is the CPU load accounting group. Like Affinity, it uses padding,
	// and is empty when accounting is off.
	Workload Workload

	// DeferFrame stores a pointer to the (stack allocated) defer frame of the
	// goroutine that is used for the recover builtin.
	DeferFrame unsafe.Pointer

	// SynctestBubble identifies the synctest bubble this task belongs to.
	SynctestBubble unsafe.Pointer
}

const (
	// Initial state: the goroutine state is saved on the stack.
	RunStatePaused = iota

	// The goroutine is running right now.
	RunStateRunning

	// The goroutine is running, but already marked as "can resume".
	// The next call to Pause() won't actually pause the goroutine.
	RunStateResuming
)

// DataUint32 returns the Data field as a uint32. The value is only valid after
// setting it through SetDataUint32 or by storing to it using DataAtomicUint32.
func (t *Task) DataUint32() uint32 {
	return *(*uint32)(unsafe.Pointer(&t.Data))
}

// SetDataUint32 updates the uint32 portion of the Data field (which could be
// the first 4 or last 4 bytes depending on the architecture endianness).
func (t *Task) SetDataUint32(val uint32) {
	*(*uint32)(unsafe.Pointer(&t.Data)) = val
}

// DataAtomicUint32 returns the Data field as an atomic-if-needed Uint32 value.
func (t *Task) DataAtomicUint32() *Uint32 {
	return (*Uint32)(unsafe.Pointer(&t.Data))
}

// getGoroutineStackSize is a compiler intrinsic that returns the stack size for
// the given function and falls back to the default stack size. It is replaced
// with a load from a special section just before codegen.
func getGoroutineStackSize(fn uintptr) uintptr

//go:linkname runtime_alloc runtime.alloc
func runtime_alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer

//go:linkname runtime_freeTaskStack runtime.freeTaskStack
func runtime_freeTaskStack(ptr uintptr)

//go:linkname scheduleTask runtime.scheduleTask
func scheduleTask(*Task)

//go:linkname scheduleTaskNoWake runtime.scheduleTaskNoWake
func scheduleTaskNoWake(*Task)

func inheritSynctest(t *Task) {
	if !synctestIsEnabled() {
		return
	}
	parent := Current()
	if parent == nil || parent.SynctestBubble == nil {
		return
	}
	t.SynctestBubble = parent.SynctestBubble
	synctestTaskCreated(t)
}

func exitSynctest(t *Task) {
	if !synctestIsEnabled() {
		return
	}
	if t.SynctestBubble != nil {
		synctestTaskExited(t)
		t.SynctestBubble = nil
	}
}

//go:linkname synctestTaskCreated runtime.synctestTaskCreated
func synctestTaskCreated(*Task)

//go:linkname synctestTaskExited runtime.synctestTaskExited
func synctestTaskExited(*Task)

//go:linkname synctestTaskWake runtime.synctestTaskWake
func synctestTaskWake(*Task)

//go:linkname synctestIsEnabled runtime.synctestIsEnabled
func synctestIsEnabled() bool
