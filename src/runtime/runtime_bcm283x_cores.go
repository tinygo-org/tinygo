//go:build (bcm2711 || bcm2836 || bcm2837) && scheduler.cores

package runtime

import (
	"device/arm"
	"device/bcm"
	"runtime/volatile"
	"unsafe"
)

// The conservative and precise GCs must interrupt the other cores, which is not
// supported yet. Use -gc=leaking.

const numCPU = 4

// There are no interrupts that can wake a core yet.
const hasExternalWakeups = false

func currentCPU() uint32 {
	return uint32(arm.MPIDR()) % numCPU
}

// Implemented in targets/bcm283x_cores.S.
//
//export bcm283x_start_cores
func startCores(localBase uintptr)

func startSecondaryCores() {
	startCores(bcm.LocalBase)
}

// The function that cores 1 to 3 run, on their own system stack.
//
//export tinygo_runSecondaryCore
func runSecondaryCore() {
	waitForSecondaryCoresReady()

	schedulerLock.Lock()
	scheduler(false)
	schedulerLock.Unlock()

	// The main function returned.
	exit(0)
}

func spinLoopWait() {
	arm.Yield()
}

// An event sent before wfe is not lost, because sev sets the event register.
func coreWait() {
	arm.WFE()
}

func schedulerEndWait(core uint32) {
	schedulerWakePending[core].Store(1)
	arm.DSB()
	arm.SEV()
}

// Watchdog of the power manager. See Linux drivers/watchdog/bcm2835_wdt.c.
var (
	pmRSTC = (*volatile.Register32)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x10001c)))
	pmWDOG = (*volatile.Register32)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x100024)))
)

const (
	pmPassword      = 0x5a000000
	pmRSTCMask      = 0x30
	pmRSTCFullReset = 0x20

	// About 10 ms, so that the UART can send its last bytes.
	pmResetTicks = 655
)

// exit resets the chip, because a busy core cannot be stopped in another way.
func exit(code int) {
	pmWDOG.Set(pmPassword | pmResetTicks)
	pmRSTC.Set(pmPassword | pmRSTC.Get()&^(pmPassword|pmRSTCMask) | pmRSTCFullReset)
	for {
		arm.WFE()
	}
}

func abort() {
	exit(1)
}
