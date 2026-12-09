//go:build avr && atmega1284p

package runtime

// cpuFrequency returns the CPU frequency in hertz. machine.CPUFrequency links to it.
func cpuFrequency() uint32 {
	return 20000000
}
