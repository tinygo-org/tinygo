//go:build scheduler.cores && (gc.conservative || gc.precise || gc.boehm)

package runtime

import (
	"internal/task"
	"sync/atomic"
)

// Normally 0. During a GC scan it has various purposes for signalling between
// the core running the GC and the other cores in the system.
var gcScanState atomic.Uint32

// Start GC scan by pausing the world (all other cores) and scanning their
// stacks. It doesn't resume the world.
func gcMarkReachable() {
	// If the other cores haven't started yet (for example, when a GC cycle
	// happens during init()), we only need to scan the stack of the current
	// core.
	if secondaryCoresReady.Load() == 0 {
		// Scan the stack(s) of the current core.
		scanCurrentStack()
		if !task.OnSystemStack() {
			// Mark system stack.
			markRoots(task.SystemStack(), stackTop)
		}

		// Scan globals.
		markGlobals()

		// Nothing more to do: the other cores haven't started yet.
		return
	}

	core := currentCPU()

	// Interrupt all other cores.
	gcScanState.Store(1)
	for i := uint32(0); i < numCPU; i++ {
		if i == core {
			continue
		}
		gcPauseCore(i)
	}

	// Busy-wait until all the other cores are ready.
	for gcScanState.Load() != numCPU {
		spinLoopWait()
	}
	gcScanState.Store(0)

	// Scan the stack(s) of the current core.
	scanCurrentStack()
	if !task.OnSystemStack() {
		// Mark system stack.
		markRoots(task.SystemStack(), coreStackTop(core))
	}

	// Scan globals.
	markGlobals()

	// Signal each core in turn that they can scan the stack.
	for i := uint32(0); i < numCPU; i++ {
		if i == core {
			continue
		}

		// Wake up the core to scan the stack.
		gcSignalCore(i)

		// Busy-wait until this core finished scanning.
		for gcScanState.Load() == 0 {
			spinLoopWait()
		}
		gcScanState.Store(0)
	}

	// All the stack are now scanned.
}

//go:export tinygo_scanCurrentStack
func scanCurrentStack()

//go:export tinygo_scanstack
func scanstack(sp uintptr) {
	// Mark the current stack.
	// This function is called by scanCurrentStack, after pushing all registers
	// onto the stack.
	if task.OnSystemStack() || !isOnHeap(sp) {
		// Cortex-M takes interrupts in Handler mode, and only Thread mode can use PSP. See
		// RP2350 datasheet 3.7.4.5 table 121 and 3.7.4.6, RP2040 datasheet 2.4.3.5 table 84.
		markRoots(sp, coreStackTop(currentCPU()))
	} else {
		// This is a goroutine stack.
		markCurrentGoroutineStack(sp)
		markLiveStack(sp)
	}
}

// Resume the world after a call to gcMarkReachable.
func gcResumeWorld() {
	if secondaryCoresReady.Load() == 0 {
		// Nothing to do: the world wasn't stopped in gcMarkReachable.
		return
	}

	// Signal each core that they can resume.
	hartID := currentCPU()
	for i := uint32(0); i < numCPU; i++ {
		if i == hartID {
			continue
		}

		// Signal the core.
		gcSignalCore(i)
	}

	// Busy-wait until the core acknowledges the signal (and is going to return
	// from the interrupt handler).
	for gcScanState.Load() != numCPU-1 {
		spinLoopWait()
	}
	gcScanState.Store(0)
}
