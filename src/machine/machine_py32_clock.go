//go:build py32

package machine

// A target can set cpuFrequencyHz in the int-globals field of its target JSON.
var cpuFrequencyHz uint32 = 24_000_000

func CPUFrequency() uint32 {
	return cpuFrequencyHz
}

func setCPUFrequency(frequency uint32) {
	cpuFrequencyHz = frequency
}
