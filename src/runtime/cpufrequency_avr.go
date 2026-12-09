//go:build digispark || arduino_leonardo || (avr && atmega328p) || arduino_uno || arduino_nano || (avr && atmega328pb) || arduino_mega1280 || arduino_mega2560

package runtime

// cpuFrequency returns the CPU frequency in hertz. machine.CPUFrequency links to it.
func cpuFrequency() uint32 {
	return 16000000
}
