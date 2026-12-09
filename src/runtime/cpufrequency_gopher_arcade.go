//go:build gopher_arcade

package runtime

// cpuFrequency returns the CPU frequency in hertz. machine.CPUFrequency links to it.
func cpuFrequency() uint32 {
	return 8000000
}
