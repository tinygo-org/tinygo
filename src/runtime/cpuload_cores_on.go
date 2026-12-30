//go:build cpuload && platform.cpuload && !qemu && scheduler.cores

package runtime

// lockCounted is Lock, but bills the time it waits. A free lock costs nothing
// extra. Don't use it for atomicsLock, because the accounting uses atomics.
func (l *spinLock) lockCounted() {
	if l.CompareAndSwap(0, 1) {
		return
	}
	prev := cpuLoadSwitch(cpuLoadSpin)
	l.Lock()
	cpuLoadSwitch(prev)
}

// cpuLoadParked is the state of each core before a collection stopped it.
var cpuLoadParked [numCPU]uint8

func cpuLoadPark() {
	cpuLoadParked[currentCPU()] = cpuLoadSwitch(cpuLoadGC)
}

func cpuLoadUnpark() {
	cpuLoadSwitch(cpuLoadParked[currentCPU()])
}
