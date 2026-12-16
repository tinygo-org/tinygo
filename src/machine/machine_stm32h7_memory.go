//go:build stm32h7

package machine

import "runtime/memory"

// MemBDMA is memory that BDMA can reach, which is only D3 SRAM. Use it with
// memory.New and memory.MakeSlice. The value must match heapCapBDMA in the
// runtime.
const MemBDMA = memory.Caps(1 << 16)
