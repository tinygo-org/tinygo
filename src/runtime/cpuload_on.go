//go:build cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores)

package runtime

import (
	"internal/task"
	"runtime/interrupt"
)

// CPU load accounting bills the time of each core to one state at a time. The
// SoC package has the counters, and uses the same numbers for the states.
const (
	cpuLoadSched uint8 = iota
	cpuLoadIdle
	cpuLoadSpin
	cpuLoadGC
	cpuLoadISR
	cpuLoadUser // First of the workload groups.
)

const cpuLoadEnabled = true

// platformCPULoadSwitch ends the current state of a core and returns it.
// It runs with interrupts masked and must not take a runtime lock.
func platformCPULoadSwitch(core uint32, state uint8) (prev uint8)

func cpuLoadSwitch(state uint8) (prev uint8) {
	mask := interrupt.Disable()
	prev = platformCPULoadSwitch(currentCPU(), state)
	interrupt.Restore(mask)
	return prev
}

// cpuLoadEnterISR is called at the start of an interrupt. Pass the result to
// cpuLoadSwitch at the end.
func cpuLoadEnterISR() (prev uint8) {
	return cpuLoadSwitch(cpuLoadISR)
}

func cpuLoadResume(t *task.Task) {
	cpuLoadSwitch(cpuLoadUser + t.Workload.ID)
}

// cpuLoadSetWorkload is called by the SoC package.
func cpuLoadSetWorkload(w uint8) (prev uint8) {
	if interrupt.In() {
		panic("cpuload: SetWorkload in an interrupt")
	}
	t := task.Current()
	if t == nil {
		panic("cpuload: SetWorkload outside a goroutine")
	}
	prev = t.Workload.ID
	t.Workload.ID = w
	cpuLoadSwitch(cpuLoadUser + w)
	return prev
}
