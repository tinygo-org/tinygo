//go:build esp32p4 && scheduler.cores

package runtime

import (
	"device/esp"
	"device/riscv"
	"internal/task"
	"runtime/interrupt"
	"runtime/volatile"
	"sync/atomic"
	"unsafe"
)

// CPU interrupt line for the FROM_CPU software interrupts, on both cores.
const crossCoreCPUInterrupt = 11

func currentCPU() uint32 {
	return uint32(riscv.MHARTID.Get())
}

var crossCoreInterrupt interrupt.Interrupt

// Set (1) or clear (0) the FROM_CPU interrupt of the given core.
func signalCore(core, value uint32) {
	if core == 0 {
		esp.HP_SYS.CPU_INTR_FROM_CPU0.Set(value)
	} else {
		esp.HP_SYS.CPU_INTR_FROM_CPU1.Set(value)
	}
}

func crossCoreHandler(interrupt.Interrupt) {
	core := currentCPU()

	// Clear the source before reading the flags, so a new signal makes a new
	// edge.
	signalCore(core, 0)
	if core == 0 {
		if num := core0EnableRequest.Load(); num != 0 {
			interruptEnableLocal(num)
			core0EnableRequest.Store(0)
		}
	}
	if gcPauseRequest[core].Swap(0) != 0 {
		gcInterruptHandler(core)
	}
}

// CPU interrupt line that core 1 asked core 0 to enable, or 0.
var core0EnableRequest atomic.Uint32

// Enable a CPU interrupt line on core 0. Called by interrupt.Enable on core 1,
// which must have interrupts enabled so the GC can still pause it.
func enableInterruptOnCore0(num uint32) {
	for !core0EnableRequest.CompareAndSwap(0, num) {
		spinLoopWait()
	}
	signalCore(0, 1)
	for core0EnableRequest.Load() != 0 {
		spinLoopWait()
	}
}

//go:linkname interruptEnableLocal runtime/interrupt.enableLocal
func interruptEnableLocal(num uint32)

// Route the FROM_CPU interrupt of the calling core and enable it.
func initCrossCoreInterrupt(core uint32) {
	// The interrupt matrix takes the CLIC source number.
	if core == 0 {
		interruptMapCore0(irqFromCPUIntr0).Set(crossCoreCPUInterrupt + clicExtIntrNumOffset)
	} else {
		interruptMapCore1(irqFromCPUIntr1).Set(crossCoreCPUInterrupt + clicExtIntrNumOffset)
	}
	signalCore(core, 0)
	if core == 0 {
		// Enable through the handle, so the compiler keeps the handler.
		crossCoreInterrupt.Enable()
	} else {
		interruptEnableLocal(crossCoreCPUInterrupt)
	}
}

func startSecondaryCores() {
	crossCoreInterrupt = interrupt.New(crossCoreCPUInterrupt, crossCoreHandler)
	initCrossCoreInterrupt(0)

	startCore1()

	// The GC can pause core 1 only after it has enabled its interrupt.
	for core1Started.Load() == 0 {
		spinLoopWait()
	}
}

//go:extern call_start_cpu1
var call_start_cpu1 [0]byte

// The function that is started on the second core, from call_start_cpu1.
//
//export tinygo_runCore1
func runCore1() {
	interruptInit()
	initCrossCoreInterrupt(1)
	core1Started.Store(1)

	waitForSecondaryCoresReady()

	schedulerLock.Lock()
	scheduler(false)
	schedulerLock.Unlock()

	exit(0)
}

// wfi wakes on a pending interrupt even with MSTATUS.MIE clear, so a wake sent
// after the unlock is not lost. MIE goes on briefly so a GC pause request can run.
func coreWait() {
	riscv.Asm("wfi")
	riscv.MSTATUS.SetBits(riscv.MSTATUS_MIE)
	riscv.MSTATUS.ClearBits(riscv.MSTATUS_MIE)
}

// The GC interrupted this core for the stop-the-world phase.
// This function handles that, and only returns after the stop-the-world phase
// ended.
func gcInterruptHandler(core uint32) {
	// Let the GC know we're ready.
	gcScanState.Add(1)

	// Wait until we get a signal to start scanning.
	gcWaitForSignal(core)

	// Scan the stack(s) of this core.
	scanCurrentStack()
	if !task.OnSystemStack() {
		// Mark system stack.
		markRoots(task.SystemStack(), coreStackTop(core))
	}

	// Signal we've finished scanning.
	gcScanState.Store(1)

	// Wait until we get a signal that the stop-the-world phase has ended.
	gcWaitForSignal(core)

	// Signal we received the signal and are going to exit the interrupt.
	gcScanState.Add(1)
}

// Interrupt sources of the FROM_CPU interrupts, from ETS_FROM_CPU_INTR0_SOURCE
// in ESP-IDF components/soc/esp32p4/include/soc/interrupts.h.
const (
	irqFromCPUIntr0 = 79
	irqFromCPUIntr1 = 80
)

// interruptMapCore1 returns the interrupt matrix register of core 1 for
// interrupt source irq.
func interruptMapCore1(irq int) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.INTERRUPT_CORE1.CORE_1_INTR_MAP[0]), irq*4))
}
