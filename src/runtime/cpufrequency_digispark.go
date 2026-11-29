//go:build digispark

package runtime

// cpuFrequency returns the CPU frequency in hertz. machine.CPUFrequency links to it.
// Micronucleus tunes the internal oscillator to 16.5 MHz for software USB,
// see firmware/configuration/t85_default/Makefile.inc in micronucleus.
func cpuFrequency() uint32 {
	return 16500000
}
