//go:build esp32 || esp32c3 || esp32s3

package deepsleep

import (
	"device/esp"
	"runtime/volatile"
)

// RetainedCount is the number of retained registers, RTC_CNTL STORE2 and STORE3. STORE0
// and STORE1 hold ADC or exception data, ESP-IDF rom/rtc.h reserves STORE4 to STORE7.
const RetainedCount = 2

var retained = [RetainedCount]*volatile.Register32{&esp.RTC_CNTL.STORE2, &esp.RTC_CNTL.STORE3}

// ReadRetained returns retained register i.
func ReadRetained(i int) uint32 {
	return retained[i].Get()
}

// WriteRetained sets retained register i. The value survives deep sleep and core resets, also
// the software system reset, but not a system or chip reset such as power on or brown out.
func WriteRetained(i int, value uint32) {
	retained[i].Set(value)
}
