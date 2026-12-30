//go:build baremetal && !qemu && platformhooks && scheduler.cores

package runtime

import (
	"device"
	"internal/task"
	"sync/atomic"
)

const hasExternalWakeups = true

// Platform-provided multicore hooks (satisfied via //go:linkname from the SoC or board package).
func platformCurrentCPU() uint32
func platformStartSecondaryCores()
func platformCoreWait()
func platformWakeCore(core uint32)
func platformGCPauseCore(core uint32)
func platformGCSignalCore(core uint32)
func platformCoreStackTop(core uint32) uintptr

func currentCPU() uint32 {
	return platformCurrentCPU()
}

func startSecondaryCores() {
	platformStartSecondaryCores()
}

func gcPauseCore(core uint32) {
	platformGCPauseCore(core)
}

func gcSignalCore(core uint32) {
	platformGCSignalCore(core)
}

func coreStackTop(core uint32) uintptr {
	return platformCoreStackTop(core)
}

func spinLoopWait() {
	device.Asm("nop")
}

var (
	// Set to 1 by interruptSleepTicksMulticore to end a sleep in sleepTicks.
	sleepWake [numCPU]atomic.Uint32

	// Set to 1 while a core waits or sleeps with no goroutine to run.
	coreIdle [numCPU]atomic.Uint32

	// Set to 1 by schedulerEndWait to end a wait in schedulerUnlockAndWait.
	schedulerWakePending [numCPU]atomic.Uint32
)

// Put the scheduler to sleep, since there are no tasks to run.
// This will unlock the scheduler lock, and must be called with the scheduler
// lock held.
func schedulerUnlockAndWait() {
	core := currentCPU()
	waitingCores |= 1 << core

	// Interrupts stay masked from the unlock until the lock is taken again,
	// except where platformCoreWait unmasks them.
	state := schedulerLock.unlockMasked()
	coreIdle[core].Store(1)
	prev := cpuLoadSwitch(cpuLoadIdle)
	for schedulerWakePending[core].Swap(0) == 0 {
		platformCoreWait()
	}
	cpuLoadSwitch(prev)
	coreIdle[core].Store(0)
	schedulerLock.lockMasked(state)
}

// End schedulerUnlockAndWait on the given core.
func schedulerEndWait(core uint32) {
	schedulerWakePending[core].Store(1)
	platformWakeCore(core)
}

// Almost identical to sleepTicks, except that it will unlock/lock the scheduler
// while sleeping and is interruptible by interruptSleepTicksMulticore.
// This may only be called with the scheduler lock held.
func sleepTicksMulticore(d timeUnit) {
	core := currentCPU()
	sleepingCore = uint8(core)
	sleepWake[core].Store(0)

	schedulerLock.Unlock()
	coreIdle[core].Store(1)
	prev := cpuLoadSwitch(cpuLoadIdle)
	sleepTicks(d)
	cpuLoadSwitch(prev)
	coreIdle[core].Store(0)
	schedulerLock.Lock()

	sleepingCore = 0xff
}

// Interrupt an ongoing call to sleepTicksMulticore on another core.
// Must be called with the scheduler lock held.
func interruptSleepTicksMulticore(wakeup timeUnit) {
	if hasSleepingCore() {
		core := uint32(sleepingCore)
		sleepWake[core].Store(1)
		platformWakeCore(core)
	}
}

func sleepWoken(core uint32) bool {
	return sleepWake[core].Load() != 0
}

// Runtime helpers callable via //go:linkname from out-of-tree SoC multicore drivers.

// platformSecondaryCoreMain enters the cooperative scheduler on a secondary core
// after the SoC has finished per-core hardware initialization and enabled the GC IRQ.
func platformSecondaryCoreMain() {
	waitForSecondaryCoresReady()
	schedulerLock.Lock()
	scheduler(false)
	schedulerLock.Unlock()
	exit(0)
}

// platformGCParkReady notifies the GC coordinator that this core has paused in
// its stop-the-world interrupt handler.
func platformGCParkReady() {
	cpuLoadPark()
	gcScanState.Add(1)
}

// platformGCScanStack scans this core's current stack (and system stack if
// currently running on a goroutine stack) and notifies the GC coordinator.
// An idle core holds no live pointers; skipping it prevents stale stack slots
// from pinning exited goroutines. SystemStack is 0 before the first task switch.
func platformGCScanStack() {
	core := currentCPU()
	if coreIdle[core].Load() == 0 {
		scanCurrentStack()
		if sp := task.SystemStack(); sp != 0 && !task.OnSystemStack() {
			markRoots(sp, coreStackTop(core))
		}
	}
	gcScanState.Store(1)
}

// platformGCResumeAck acknowledges the GC resume signal before returning from
// the stop-the-world interrupt handler.
func platformGCResumeAck() {
	cpuLoadUnpark()
	gcScanState.Add(1)
}

// platformSleepWoken reports whether another core interrupted sleepTicksMulticore
// on the given core.
func platformSleepWoken(core uint32) bool {
	return sleepWoken(core)
}
