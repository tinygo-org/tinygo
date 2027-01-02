//go:build (rp2040 || rp2350) && scheduler.cores

package runtime

import (
	"device/arm"
	"device/rp2"
	"runtime/volatile"
	"sync/atomic"
)

// Return the current core number: 0 or 1.
func currentCPU() uint32 {
	return rp2.SIO.CPUID.Get()
}

// Set to 1 by schedulerEndWait to end a wait in schedulerUnlockAndWait.
var schedulerWakePending [2]uint32

// Put the scheduler to sleep, since there are no tasks to run.
// This will unlock the scheduler lock, and must be called with the scheduler
// lock held.
func schedulerUnlockAndWait() {
	core := currentCPU()
	waitingCores |= 1 << core
	schedulerWakePending[core] = 0
	schedulerLock.Unlock()

	// The sev in Unlock also sets the local event register, so one wfe returns at once.
	// See the Arm Cortex-M33 Devices Generic User Guide (100235) section 4.13.11.
	for volatile.LoadUint32(&schedulerWakePending[core]) == 0 {
		arm.WFE()
	}
	schedulerLock.Lock()
}

// End schedulerUnlockAndWait on the given core.
func schedulerEndWait(core uint32) {
	volatile.StoreUint32(&schedulerWakePending[core], 1)
	arm.SEV()
}

// Almost identical to sleepTicks, except that it will unlock/lock the scheduler
// while sleeping and is interruptible by interruptSleepTicksMulticore.
// This may only be called with the scheduler lock held.
func sleepTicksMulticore(d timeUnit) {
	sleepingCore = uint8(currentCPU())

	// Note: interruptSleepTicksMulticore will be able to interrupt this, since
	// it executes the "sev" instruction which would make sleepTicks return
	// immediately without sleeping. Even if it happens while configuring the
	// sleep operation.

	schedulerLock.Unlock()
	sleepTicks(d)
	schedulerLock.Lock()

	sleepingCore = 0xff
}

// Interrupt an ongoing call to sleepTicksMulticore on another core.
func interruptSleepTicksMulticore(wakeup timeUnit) {
	arm.SEV()
}

// Interrupt request from core 1, cleared by core 0 once it is applied.
var rp2Core0InterruptRequest atomic.Uint32

// rp2SetInterruptCore0 enables or disables an interrupt in the NVIC of core 0.
// On core 1 it must not run in an interrupt handler or with interrupts disabled.
func rp2SetInterruptCore0(irq, priority uint32, enable bool) {
	req := rp2InterruptRequest(irq, priority, enable)
	if currentCPU() == 0 {
		rp2SetInterrupt(req)
		return
	}
	for !rp2Core0InterruptRequest.CompareAndSwap(0, req) {
		spinLoopWait()
	}
	multicore_fifo_push_blocking(rp2SIOFIFOCommandInterrupt)
	for rp2Core0InterruptRequest.Load() != 0 {
		spinLoopWait()
	}
}

func rp2InterruptRequestHandler() {
	rp2SetInterrupt(rp2Core0InterruptRequest.Load())
	rp2Core0InterruptRequest.Store(0)
	arm.SEV()
}
