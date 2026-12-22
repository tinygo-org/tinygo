//go:build sam && (atsamd21 || atsamd51 || atsame5x)

package machine

// bootloaderDelay is the delay in USB frames of 1 ms, as in ArduinoCore-samd.
const bootloaderDelay = 250

// bootloaderFrames is only used in the USB interrupt. It is 0 if no reset is pending.
var bootloaderFrames uint32

// scheduleBootloader enters the bootloader after the host completes its requests.
func scheduleBootloader() {
	bootloaderFrames = bootloaderDelay
	enableFrameInterrupts()
}

func cancelBootloader() {
	if bootloaderFrames != 0 {
		bootloaderFrames = 0
		disableFrameInterrupts()
	}
}

func bootloaderFrame() {
	if bootloaderFrames == 0 {
		return
	}
	bootloaderFrames--
	if bootloaderFrames == 0 {
		EnterBootloader()
	}
}

// bootloaderSuspend handles a bus suspend, after which no more frames arrive.
func bootloaderSuspend() {
	if bootloaderFrames != 0 {
		EnterBootloader()
	}
}
