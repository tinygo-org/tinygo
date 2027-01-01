//go:build esp8266 && esp8266_wifi

package runtime

import (
	"internal/task"
	"unsafe"
)

//go:extern _iram_bss_start
var _iram_bss_start [0]byte

//go:extern _iram_bss_end
var _iram_bss_end [0]byte

//go:linkname tinygo_wifi_poll tinygo_wifi_poll_c
func tinygo_wifi_poll()

func esp8266WiFiPollInterval() timeUnit {
	return 312 // about one millisecond at the FRC1 tick rate
}

func esp8266WiFiPreinit() {
	ptr := unsafe.Pointer(&_iram_bss_start)
	for ptr != unsafe.Pointer(&_iram_bss_end) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

func esp8266WiFiPoll() {
	tinygo_wifi_poll()
}

//export tinygo_wifi_delay_ms
func tinygo_wifi_delay_ms(ms uint32) {
	if ms == 0 {
		Gosched()
		return
	}
	sleep(int64(ms) * 1000000)
}

//export tinygo_wifi_yield
func tinygo_wifi_yield() {
	tinygo_wifi_poll()
	Gosched()
}

//export tinygo_wifi_time_us
func tinygo_wifi_time_us() int64 {
	return ticksToNanoseconds(ticks()) / 1000
}

//export tinygo_wifi_write
func tinygo_wifi_write(p unsafe.Pointer, n uintptr) {
	printstring(unsafe.String((*byte)(p), int(n)))
}

//export tinygo_wifi_task_start
func tinygo_wifi_task_start(fn unsafe.Pointer, arg unsafe.Pointer, stackSize uintptr) {
	task.StartTask(uintptr(fn), arg, stackSize)
}

//export tinygo_wifi_heap_free
func tinygo_wifi_heap_free() uintptr {
	meta := uintptr(metadataStart)
	if meta <= heapStart {
		return 0
	}
	return meta - heapStart
}
