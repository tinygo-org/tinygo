package main

// Hardware test for the heap regions of the STM32H743 and STM32H753, see
// src/runtime/heap_regions_stm32h7.go. Flash it to a NUCLEO-H753ZI with
//
//	tinygo flash -target=nucleo-h753zi -monitor examples/heapregions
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

	"device/stm32"
)

type region struct {
	name       string
	start, end uintptr
}

var regions = []region{
	{"AXI", 0x24000000, 0x24080000},
	{"D2", 0x30000000, 0x30048000},
	{"DTCM", 0x20000000, 0x20020000},
	{"D3", 0x38000000, 0x38010000},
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

//go:section .d2_bss
var d2Global [64]uint32

//go:section .d3_bss
var d3Global = [4]uint32{1, 2, 3, 4}

var lines []string
var passed, failed int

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
	// AXI (512K) and D2 (288K) serve new. Minus stack, globals and metadata.
	check(ms.HeapSys > 700*1024, "heap size", "HeapSys %d bytes, want more than 700K", ms.HeapSys)

	testGlobals()
	testGeneral()
	testCaps()
	testBDMA()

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

func testGlobals() {
	ok := regionOf(unsafe.Pointer(&d2Global[0])) == "D2"
	zero := true
	for _, v := range d2Global {
		zero = zero && v == 0
	}
	check(ok && zero, ".d2_bss global", "in %s, zeroed %v", regionOf(unsafe.Pointer(&d2Global[0])), zero)

	// interp must not fold this initializer into a NOLOAD section.
	init := d3Global == [4]uint32{1, 2, 3, 4}
	check(regionOf(unsafe.Pointer(&d3Global[0])) == "D3" && init, ".d3_bss global", "in %s, initialized %v", regionOf(unsafe.Pointer(&d3Global[0])), init)
}

// testGeneral allocates more than AXI SRAM can hold with plain make, checks
// that new uses AXI first, then D2, and never DTCM or D3, and that the data
// survives a GC.
func testGeneral() {
	const chunk = 16 * 1024
	const total = 640 * 1024
	counts := map[string]int{}
	var list *node
	first := ""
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
		counts[r]++
	}
	info("640K in 16K chunks: AXI=%d D2=%d DTCM=%d D3=%d", counts["AXI"], counts["D2"], counts["DTCM"], counts["D3"])
	check(first == "AXI", "AXI first", "first chunk in %s", first)
	check(counts["D2"] > 0, "uses D2", "%d chunks in D2", counts["D2"])
	check(counts["DTCM"] == 0 && counts["D3"] == 0, "new skips DTCM and D3", "DTCM=%d D3=%d", counts["DTCM"], counts["D3"])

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
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	// Informational, a conservative GC may still see a stale pointer.
	info("HeapInuse %d after freeing the 640K", ms.HeapInuse)
}

func testCaps() {
	f := memory.New[[256]uint32](memory.Fast)
	check(regionOf(unsafe.Pointer(f)) == "DTCM", "memory.Fast", "in %s, caps 0x%x", regionOf(unsafe.Pointer(f)), memory.CapsOf(unsafe.Pointer(f)))

	b := memory.MakeSlice[byte](machine.MemBDMA, 1024, 1024)
	caps := memory.CapsOf(unsafe.Pointer(&b[0]))
	check(regionOf(unsafe.Pointer(&b[0])) == "D3" && caps&machine.MemBDMA != 0, "machine.MemBDMA", "in %s, caps 0x%x", regionOf(unsafe.Pointer(&b[0])), caps)

	r := memory.New[[16]uint32](memory.Retained)
	check(regionOf(unsafe.Pointer(r)) == "D3", "memory.Retained", "in %s", regionOf(unsafe.Pointer(r)))

	d := memory.MakeSlice[byte](memory.DMA, 4096, 4096)
	reg := regionOf(unsafe.Pointer(&d[0]))
	check(reg == "AXI" || reg == "D2" || reg == "D3", "memory.DMA", "in %s", reg)

	// Objects in caps regions keep what they point to alive.
	type holder struct{ p *[64]byte }
	h := memory.New[holder](machine.MemBDMA)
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
	check(ok, "pointer from D3 object", "pointee intact after GC %v", ok)
	runtime.KeepAlive(f)
	runtime.KeepAlive(r)
	runtime.KeepAlive(d)
}

// testBDMA copies a buffer with BDMA in memory to memory mode. The buffers are
// in D3 SRAM, which is not cached, so no cache maintenance is needed. See
// "Basic direct memory access controller (BDMA)" in RM0433.
func testBDMA() {
	stm32.RCC.AHB4ENR.SetBits(stm32.RCC_AHB4ENR_BDMAEN)
	stm32.RCC.AHB4ENR.Get()

	src := memory.MakeSlice[byte](machine.MemBDMA, 512, 512)
	dst := memory.MakeSlice[byte](machine.MemBDMA, 512, 512)
	for i := range src {
		src[i] = byte(i*3 + 1)
	}
	teif, done := bdmaCopy(dst, src)
	bad := 0
	for i := range dst {
		if dst[i] != src[i] {
			bad++
		}
	}
	check(done && !teif && bad == 0, "BDMA copy D3 to D3", "done %v, transfer error %v, %d bad bytes", done, teif, bad)

	// BDMA cannot reach AXI SRAM, so this is expected to fail. Informational.
	axi := make([]byte, 512)
	teif, done = bdmaCopy(dst, axi)
	info("BDMA from AXI (expected to fail): done %v, transfer error %v, source in %s", done, teif, regionOf(unsafe.Pointer(&axi[0])))
}

func bdmaCopy(dst, src []byte) (teif, done bool) {
	ch := &stm32.BDMA.CH[0]
	ch.CR.Set(0)
	stm32.BDMA.IFCR.Set(stm32.BDMA_IFCR_CGIF0)
	// In memory to memory mode with DIR=0, PAR is the source.
	ch.PAR.Set(uint32(uintptr(unsafe.Pointer(&src[0]))))
	ch.M0AR.Set(uint32(uintptr(unsafe.Pointer(&dst[0]))))
	ch.NDTR.Set(uint32(len(dst)))
	ch.CR.Set(stm32.BDMA_CH_CR_MEM2MEM | stm32.BDMA_CH_CR_MINC | stm32.BDMA_CH_CR_PINC | stm32.BDMA_CH_CR_EN)
	for i := 0; i < 1000000; i++ {
		isr := stm32.BDMA.ISR.Get()
		if isr&stm32.BDMA_ISR_TEIF0 != 0 {
			teif = true
			break
		}
		if isr&stm32.BDMA_ISR_TCIF0 != 0 {
			done = true
			break
		}
	}
	ch.CR.Set(0)
	stm32.BDMA.IFCR.Set(stm32.BDMA_IFCR_CGIF0)
	return
}
