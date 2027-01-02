package main

// Hardware test for the heap regions of the ESP32-S3, see
// src/runtime/heap_regions_esp32s3.go. Flash it to an ESP32-S3-DevKitC-1
// N16R8 with
//
//	tinygo flash -target=esp32s3-n16r8-devkit-heapregions -serial=usb -monitor examples/heapregions
//
// It prints a report that ends with RESULT: PASS or RESULT: FAIL, and repeats
// the report every 10 seconds.

import (
	"fmt"
	"machine"
	"runtime"
	"runtime/memory"
	"time"
	"unsafe"
)

type region struct {
	name       string
	start, end uintptr
}

var regions = []region{
	{"PSRAM", 0x3d000000, 0x3d800000},
	{"DRAM", 0x3fc8a000, 0x3fceb710},
}

func regionOf(p unsafe.Pointer) string {
	a := uintptr(p)
	for _, r := range regions {
		if a >= r.start && a < r.end {
			return r.name
		}
	}
	return fmt.Sprintf("unknown(0x%08x)", a)
}

var lines []string
var passed, failed int
var ms runtime.MemStats

func check(ok bool, name string, format string, args ...interface{}) {
	status := "PASS"
	if ok {
		passed++
	} else {
		status = "FAIL"
		failed++
	}
	lines = append(lines, fmt.Sprintf("[%s] %s: %s", status, name, fmt.Sprintf(format, args...)))
}

func info(format string, args ...interface{}) {
	lines = append(lines, "[INFO] "+fmt.Sprintf(format, args...))
}

type node struct {
	next *node
	buf  []byte
}

func main() {
	time.Sleep(3 * time.Second)
	println("heapregions: running tests")

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	info("HeapSys=%d HeapIdle=%d HeapInuse=%d", ms.HeapSys, ms.HeapIdle, ms.HeapInuse)
	// PSRAM (8M) and DRAM serve new. Minus stack, globals and metadata.
	check(ms.HeapSys > 8*1024*1024, "heap size", "HeapSys %d bytes, want more than 8M", ms.HeapSys)

	testGeneral()
	testCaps()
	testPSRAMUnavail()

	result := "PASS"
	if failed > 0 {
		result = "FAIL"
	}
	for {
		println("==== heapregions report ====")
		for _, l := range lines {
			println(l)
		}
		println("RESULT:", result, passed, "passed", failed, "failed")
		time.Sleep(10 * time.Second)
	}
}

// testGeneral allocates more than DRAM can hold with make and checks that
// new uses PSRAM first, then DRAM, and that the data survives a GC.
func testGeneral() {
	const chunk = 64 * 1024
	const total = 8 * 1024 * 1024
	counts := map[string]int{}
	var list *node
	first := ""
	unknown := 0
	for i := 0; i < total/chunk; i++ {
		n := &node{buf: make([]byte, chunk), next: list}
		for j := range n.buf {
			n.buf[j] = byte(i*7 + j)
		}
		list = n
		r := regionOf(unsafe.Pointer(&n.buf[0]))
		if first == "" {
			first = r
		}
		if r == "PSRAM" || r == "DRAM" {
			counts[r]++
		} else {
			unknown++
		}
	}
	info("8M in 64K chunks: PSRAM=%d DRAM=%d unknown=%d", counts["PSRAM"], counts["DRAM"], unknown)
	check(first == "PSRAM", "PSRAM first", "first chunk in %s", first)
	check(counts["DRAM"] > 0, "spills to DRAM", "%d chunks in DRAM", counts["DRAM"])
	check(unknown == 0, "nothing outside the regions", "%d unknown chunks", unknown)

	runtime.GC()
	bad := 0
	i := total/chunk - 1
	for n := list; n != nil; n = n.next {
		for j := range n.buf {
			if n.buf[j] != byte(i*7+j) {
				bad++
			}
		}
		i--
	}
	check(bad == 0, "data after GC", "%d bad bytes", bad)

	list = nil
	runtime.GC()
	runtime.ReadMemStats(&ms)
	info("HeapInuse %d after freeing the 8M", ms.HeapInuse)
}

// testCaps checks that DMA allocations land in the DRAM extra region and that
// objects with caps keep what they point to alive.
func testCaps() {
	d := memory.MakeSlice[byte](memory.DMA, 4096, 4096)
	caps := memory.CapsOf(unsafe.Pointer(&d[0]))
	check(regionOf(unsafe.Pointer(&d[0])) == "DRAM" && caps&memory.DMA != 0, "memory.DMA", "in %s, caps 0x%x", regionOf(unsafe.Pointer(&d[0])), caps)

	type holder struct{ p *[64]byte }
	h := memory.New[holder](memory.DMA)
	h.p = new([64]byte)
	for i := range h.p {
		h.p[i] = byte(i)
	}
	runtime.GC()
	for i := 0; i < 64; i++ {
		_ = make([]byte, 1024)
	}
	ok := true
	for i := range h.p {
		ok = ok && h.p[i] == byte(i)
	}
	check(ok, "pointer from DRAM object", "pointee intact after GC %v", ok)
	runtime.KeepAlive(h)
	runtime.KeepAlive(d)
}

// testPSRAMUnavail checks that machine.PSRAM is not handed out while the GC
// heap covers the PSRAM window.
func testPSRAMUnavail() {
	buf := machine.PSRAM()
	check(len(buf) == 0, "machine.PSRAM unavailable", "len %d", len(buf))
}
