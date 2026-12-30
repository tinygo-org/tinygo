//go:build scheduler.cores

package runtime

import "internal/task"

type runtimeSpinLock struct {
	state task.Uint32
}

func (lock *runtimeSpinLock) Lock() {
	if cpuLoadEnabled && lock.state.CompareAndSwap(0, 1) {
		return
	}
	prev := cpuLoadSwitch(cpuLoadSpin)
	for !lock.state.CompareAndSwap(0, 1) {
	}
	cpuLoadSwitch(prev)
}

func (lock *runtimeSpinLock) Unlock() {
	lock.state.Store(0)
}

type timerLock = runtimeSpinLock
type randLock = runtimeSpinLock
type synctestLock = runtimeSpinLock
type channelLock = runtimeSpinLock
