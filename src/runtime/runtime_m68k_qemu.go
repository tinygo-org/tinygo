//go:build m68k && qemu

package runtime

// This file implements a bare metal program for QEMU user mode emulation, with
// the system calls of Linux/m68k for the console, the time and the exit.

const clockMonotonic = 1

//export tinygo_m68k_exit
func m68kExit(code int32)

//go:noescape
//export tinygo_m68k_nanosleep
func m68kNanosleep(duration, remain *m68kTimespec) int32

//go:noescape
//export tinygo_m68k_clock_gettime
func m68kClockGettime(clock int32, ts *m68kTimespec) int32

type m68kTimespec struct {
	sec  int32
	nsec int32
}

//export main
func main() {
	initStdio()
	run()
	exit(0)
}

func ticks() timeUnit {
	var ts m68kTimespec
	m68kClockGettime(clockMonotonic, &ts)
	return timeUnit(ts.sec)*1000_000_000 + timeUnit(ts.nsec)
}

func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks)
}

func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns)
}

func sleepTicks(d timeUnit) {
	ts := m68kTimespec{int32(d / 1000_000_000), int32(d % 1000_000_000)}
	m68kNanosleep(&ts, nil)
}

func abort() {
	exit(1)
}

func exit(code int) {
	m68kExit(int32(code))
	for {
	}
}
