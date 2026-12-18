//go:build esp.clic

package esp

import (
	"runtime/volatile"
	"unsafe"
)

// CLICExtIntrNumOffset is CLIC_EXT_INTR_NUM_OFFSET in ESP-IDF. CPU interrupt n
// is CLIC source n+16, the value of mcause and of the interrupt matrix map.
const CLICExtIntrNumOffset = 16

// Values for SetAttr with MODE [7:6] 0b11 and SHV 0 for the MTVEC jump table.
// TRIG [2:1] is 00 for level and 01 for rising edge.
const (
	CLICAttrLevel = 0xC0
	CLICAttrEdge  = 0xC2
)

// CTL bits [7:5] hold the level (NLBITS=3) and bits [4:0] must be written as 1.
// See NLBITS_TO_BYTE in ESP-IDF.
const (
	clicNLBITS      = 3
	clicMaxPriority = (1 << clicNLBITS) - 1
	clicLowBits     = (1 << (8 - clicNLBITS)) - 1
)

// clicThreshAddr is CLIC_INT_THRESH_REG in ESP-IDF clic_reg.h.
// TODO: use CLIC.INT_THRESH after https://github.com/esp-rs/esp-pacs/pull/553.
const clicThreshAddr = 0x20800008

// clicSource returns the CLIC source of CPU interrupt n. Source n+16 accepts
// writes, source n is reserved.
func clicSource(n uintptr) uintptr {
	return n + CLICExtIntrNumOffset
}

func clicEncodePriority(level uint8) uint8 {
	if level > clicMaxPriority {
		level = clicMaxPriority
	}
	return level<<(8-clicNLBITS) | clicLowBits
}

// SetPriority sets the priority of CPU interrupt n. Levels above 7 are clamped.
func (o *CLIC_Type) SetPriority(n uintptr, level uint8) {
	o.INT[clicSource(n)].CTL.Set(clicEncodePriority(level))
}

// Priority returns the priority of CPU interrupt n.
func (o *CLIC_Type) Priority(n uintptr) uint8 {
	return o.INT[clicSource(n)].CTL.Get() >> (8 - clicNLBITS)
}

// SetEnable enables or disables CPU interrupt n.
func (o *CLIC_Type) SetEnable(n uintptr, enable bool) {
	reg := &o.INT[clicSource(n)].IE
	if enable {
		reg.Set(1)
	} else {
		reg.Set(0)
	}
}

// SetAttr sets the ATTR register of CPU interrupt n to CLICAttrLevel or
// CLICAttrEdge.
func (o *CLIC_Type) SetAttr(n uintptr, attr uint8) {
	o.INT[clicSource(n)].ATTR.Set(attr)
}

// ClearPending clears the pending bit of CPU interrupt n.
func (o *CLIC_Type) ClearPending(n uintptr) {
	o.INT[clicSource(n)].IP.Set(0)
}

// SetThreshold sets CLIC_CPU_INT_THRESH in bits [31:24] of
// CLIC_INT_THRESH_REG. Interrupts with priority <= threshold are masked.
func (o *CLIC_Type) SetThreshold(threshold uint8) {
	reg := (*volatile.Register32)(unsafe.Pointer(uintptr(clicThreshAddr)))
	reg.Set(uint32(clicEncodePriority(threshold)) << 24)
}
