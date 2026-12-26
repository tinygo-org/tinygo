//go:build !cortexm && !arm7tdmi

package arm

// InvalidateICache drops all instruction cache lines and branch predictions.
//
//export tinygo_arm_invalidate_icache
func InvalidateICache()

// CleanDCache writes the data cache lines that hold [addr, addr+size) to memory.
//
//export tinygo_arm_clean_dcache
func CleanDCache(addr, size uintptr)

// InvalidateDCache drops the data cache lines that hold [addr, addr+size).
// Dirty data in those lines is lost.
//
//export tinygo_arm_invalidate_dcache
func InvalidateDCache(addr, size uintptr)
