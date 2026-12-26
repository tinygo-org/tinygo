//go:build baremetal && !qemu && platformhooks && scheduler.cores && platform.hwspinlock

package runtime

// Platform-provided hardware spinlock hooks (e.g. RP2040/RP2350 SIO spinlocks),
// satisfied via //go:linkname from the SoC package.
func platformSpinLock(id uint8)
func platformSpinUnlock(id uint8)

var (
	printLock     = spinLock{id: 20}
	schedulerLock = schedulerSpinLock{spinLock: spinLock{id: 21}}
	atomicsLock   = spinLock{id: 22}
	futexLock     = spinLock{id: 23}
)

type spinLock struct {
	id uint8
}

func (l *spinLock) Lock() {
	platformSpinLock(l.id)
}

func (l *spinLock) Unlock() {
	platformSpinUnlock(l.id)
}
