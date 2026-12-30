//go:build (scheduler.cores || rp2040 || rp2350 || (tinygo.riscv && qemu)) && !(cpuload && platform.cpuload && !qemu && scheduler.cores)

package runtime

func (l *spinLock) lockCounted() { l.Lock() }

func cpuLoadPark()   {}
func cpuLoadUnpark() {}
