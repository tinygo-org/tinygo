//go:build esp32p4

// Repro for the ESP32-P4 rev<3 SRAM/heap bug.
//
// On rev<3 chips (ECO2, chip revision v1.x) ESP-IDF reserves the top of SRAM
// for the L2 cache: SRAM_HIGH_END is 0x4FF40000 + 0x80000 - L2 cache size,
// which is 0x4FF80000 with the 256 KB carve-out. The linker script used to end
// SRAM at 0x4FFADFC0 (the rev>=3 limit) for every revision, so the heap,
// including the GC block-state metadata, extended into the reserved window.
// Large PSRAM writes evict the metadata cache line, the block state for the
// main goroutine's Task reads back as free, and the next collection frees the
// live task.
//
// The runtime now lowers heapEnd to 0x4FF80000 on rev<3, and a linker ASSERT
// keeps static data below that limit.
//
// Run:
//
//	tinygo flash -target=crowpanel-esp32p4-10-1 ./src/examples/esp32p4_rev3_sram
//
// With the runtime clamp the heap is about 195 KB on rev<3 (about 384 KB on
// rev>=3) and "round N ok" keeps printing. With the old limit the scheduler
// traps within a few rounds.
package main

import (
	"machine"
	"runtime"
	"time"
	"unsafe"
)

const (
	// PSRAM0 is mapped at 0x48000000 by the PSRAM runtime.
	psramBase = 0x48000000

	frameStride = 1024 * 600 * 2 // one 1024x600 RGB565 frame
	frameCount  = 2
)

var keep [4][]byte

func main() {
	println("esp32p4 rev<3 heap metadata repro")

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	heap := uint32(m.Sys)

	frames := unsafe.Slice((*byte)(unsafe.Pointer(uintptr(psramBase))), frameCount*frameStride)
	for round := 0; ; round++ {
		// Match the display workload: write two full frames through the cache
		// and write them back in 256 KB chunks.
		for i := range frames {
			frames[i] = byte(i) ^ byte(round)
		}
		for off := 0; off < len(frames); off += 256 * 1024 {
			n := 256 * 1024
			if off+n > len(frames) {
				n = len(frames) - off
			}
			machine.CacheWriteBack(uintptr(unsafe.Pointer(&frames[off])), uintptr(n))
		}

		// Force a collection, then allocate: if the metadata was lost, the
		// collector frees the live Task and these allocations overwrite it.
		runtime.GC()
		for i := range keep {
			keep[i] = make([]byte, 16)
		}

		if round%100 == 0 {
			println("round", round, "heap", heap, "ok")
		} else {
			println("round", round, "ok")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
