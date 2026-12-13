// Deep sleep with a timer and a pin as wake sources.
//
// Each wake is a reset. The wake count stays in a retained register.
package main

import (
	"machine"
	"machine/deepsleep"
	"time"
)

func main() {
	time.Sleep(2 * time.Second)

	reason := machine.ResetReason()
	count := uint32(0)
	if reason == machine.ResetDeepSleep {
		count = deepsleep.ReadRetained(0) + 1
	}
	deepsleep.WriteRetained(0, count)
	println("reset reason:", reason.String(), "wake count:", count)

	if err := deepsleep.WakeAfter(10 * time.Second); err != nil {
		println("timer wake:", err.Error())
	}
	if err := deepsleep.WakeOnPin(wakePin, false); err != nil {
		println("pin wake:", err.Error())
	}

	println("deep sleep for 10 seconds, or until the wake pin goes low")
	time.Sleep(100 * time.Millisecond)
	if err := deepsleep.Sleep(); err != nil {
		println("sleep:", err.Error())
	}
}
