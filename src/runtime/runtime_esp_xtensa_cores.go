//go:build (esp32 || esp32s3) && scheduler.cores

package runtime

import (
	"device"
	"device/esp"
	"internal/task"
	"runtime/interrupt"
	"runtime/volatile"
	"sync/atomic"
	"unsafe"
)

// Level 1, level triggered line for the FROM_CPU software interrupts. See
// XCHAL_INT3_LEVEL in esp-idf components/xtensa/<chip>/include/xtensa/config/core-isa.h.
const crossCoreCPUInterrupt = 3

// Return the current core number: 0 or 1. PRID bit 13 is the core ID, see
// xt_utils_get_raw_core_id in esp-idf components/xtensa/include/xt_utils.h.
func currentCPU() uint32 {
	return uint32(device.AsmFull("rsr {}, PRID", nil)>>13) & 1
}

var crossCoreInterrupt interrupt.Interrupt

func crossCoreHandler(interrupt.Interrupt) {
	core := currentCPU()

	// The source is level triggered, so clear it before reading the flags.
	signalCore(core, 0)
	if core == 0 {
		if mask := core0EnableRequest.Load(); mask != 0 {
			interruptEnableLocal(mask)
			core0EnableRequest.And(^mask)
		}
	}
	if gcPauseRequest[core].Swap(0) != 0 {
		gcInterruptHandler(core)
	}
	if flashPauseRequest[core].Swap(0) != 0 {
		state := interrupt.Disable()
		tinygo_flashPark(&flashParkState)
		interrupt.Restore(state)
	}
}

// Values of flashParkState, shared with tinygo_flashPark in esp32.S and esp32s3.S.
const (
	flashParkIdle    = 0
	flashParkLocked  = 1
	flashParkRelease = 2
)

var (
	flashSafeLock     spinLock
	flashPauseRequest [numCPU]atomic.Uint32
	flashParkState    uint32
)

//export tinygo_flashPark
func tinygo_flashPark(state *uint32)

// Stop the other core in IRAM before a flash erase or write.
// Must not be called from an interrupt or with interrupts disabled.
func espEnterFlashSafeSection() (interrupt.State, bool) {
	if secondaryCoresReady.Load() == 0 {
		return interrupt.Disable(), false
	}

	flashSafeLock.Lock()

	// Disable interrupts first, like rp2EnterFlashSafeSection. A GC pause here
	// would wait for the other core while that core waits in IRAM.
	state := interrupt.Disable()
	other := 1 - currentCPU()
	flashPauseRequest[other].Store(1)
	signalCore(other, 1)
	for volatile.LoadUint32(&flashParkState) != flashParkLocked {
		spinLoopWait()
	}
	return state, true
}

func espExitFlashSafeSection(state interrupt.State, multicore bool) {
	if multicore {
		volatile.StoreUint32(&flashParkState, flashParkRelease)
		for volatile.LoadUint32(&flashParkState) != flashParkIdle {
			spinLoopWait()
		}
		flashSafeLock.Unlock()
	}
	interrupt.Restore(state)
}

// CPU interrupt lines that core 1 asked core 0 to enable.
var core0EnableRequest atomic.Uint32

// Enable a CPU interrupt line on core 0. Called by interrupt.Enable on core 1,
// which must have interrupts enabled so the GC can still pause it.
func enableInterruptOnCore0(num uintptr) {
	bit := uint32(1) << num
	core0EnableRequest.Or(bit)
	signalCore(0, 1)
	for core0EnableRequest.Load()&bit != 0 {
		spinLoopWait()
	}
}

//go:linkname interruptEnableLocal runtime/interrupt.enableLocal
func interruptEnableLocal(mask uint32)

// Start core 1, following start_other_core in esp-idf
// components/esp_system/port/cpu_start.c.
func startSecondaryCores() {
	initCore1()
	signalCore(0, 0)
	signalCore(1, 0)
	crossCoreInterrupt = interrupt.New(crossCoreCPUInterrupt, crossCoreHandler)
	crossCoreInterrupt.Enable()

	esp.RTC_CNTL.SetOPTIONS0_SW_STALL_APPCPU_C0(0)
	esp.RTC_CNTL.SetSW_CPU_STALL_SW_STALL_APPCPU_C1(0)
	resetCore1()
	ets_set_appcpu_boot_addr(uintptr(unsafe.Pointer(&call_start_cpu1)))

	// The GC can pause core 1 only after it has enabled its interrupt.
	for core1Started.Load() == 0 {
		spinLoopWait()
	}
}

//export ets_set_appcpu_boot_addr
func ets_set_appcpu_boot_addr(addr uintptr)

//go:extern call_start_cpu1
var call_start_cpu1 [0]byte

// The function that is started on the second core, from call_start_cpu1.
//
//export tinygo_runCore1
func runCore1() {
	interruptInit()
	interruptEnableLocal(1 << crossCoreCPUInterrupt)
	core1Started.Store(1)

	waitForSecondaryCoresReady()

	schedulerLock.Lock()
	scheduler(false)
	schedulerLock.Unlock()

	exit(0)
}

// waiti lowers PS.INTLEVEL and waits in one step, so a wake sent after the
// unlock is not lost. See the Xtensa ISA Reference Manual, WAITI.
func coreWait() {
	device.Asm("waiti 0")
	interrupt.Disable()
}

// The GC interrupted this core for the stop-the-world phase.
// This function handles that, and only returns after the stop-the-world phase
// ended.
func gcInterruptHandler(core uint32) {
	// Let the GC know we're ready.
	gcScanState.Add(1)

	// Wait until we get a signal to start scanning.
	gcWaitForSignal(core)

	// An idle core holds no live pointers, and its stale stack slots and
	// registers would keep exited goroutines and their stacks alive.
	if coreIdle[core].Load() == 0 {
		// Scan the stack(s) of this core.
		scanCurrentStack()
		if !task.OnSystemStack() {
			// Mark system stack.
			markRoots(task.SystemStack(), coreStackTop(core))
		}
	}

	// Signal we've finished scanning.
	gcScanState.Store(1)

	// Wait until we get a signal that the stop-the-world phase has ended.
	gcWaitForSignal(core)

	// Signal we received the signal and are going to exit the interrupt.
	gcScanState.Add(1)
}
