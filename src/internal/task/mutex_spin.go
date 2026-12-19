//go:build scheduler.threads && (amd64 || arm64)

package task

import "device"

const mutexSpinCount = 50

func (m *Mutex) spinLock() bool {
	if NumCPU() <= 1 {
		return false
	}
	for i := 0; i < mutexSpinCount; i++ {
		device.Asm(mutexSpinHint)
		if m.futex.Load() == 0 && m.futex.CompareAndSwap(0, 1) {
			return true
		}
	}
	return false
}
