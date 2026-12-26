//go:build (baremetal || mips || mipsle) && !tinygo.wasm

// Automatically generated file. DO NOT EDIT.
// This file implements standins for non-native atomics using critical sections.

package runtime

import (
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// Documentation:
// * https://llvm.org/docs/Atomics.html
// * https://gcc.gnu.org/onlinedocs/gcc/_005f_005fsync-Builtins.html
//
// Some atomic operations are emitted inline while others are emitted as libcalls.
// How many are emitted as libcalls depends on the MCU arch and core variant.

// 16-bit atomics.

//export __atomic_load_2
func __atomic_load_2(ptr *uint16, ordering uintptr) uint16 {
	// The LLVM docs for this say that there is a val argument after the pointer.
	// That is a typo, and the GCC docs omit it.
	mask := lockAtomics()
	val := *ptr
	unlockAtomics(mask)
	return val
}

//export __atomic_store_2
func __atomic_store_2(ptr *uint16, val uint16, ordering uintptr) {
	mask := lockAtomics()
	*ptr = val
	unlockAtomics(mask)
}

func doAtomicCAS16(ptr *uint16, expected, desired uint16) uint16 {
	mask := lockAtomics()
	old := *ptr
	if old == expected {
		*ptr = desired
	}
	unlockAtomics(mask)
	return old
}

//export __sync_val_compare_and_swap_2
func __sync_val_compare_and_swap_2(ptr *uint16, expected, desired uint16) uint16 {
	return doAtomicCAS16(ptr, expected, desired)
}

//export __atomic_compare_exchange_2
func __atomic_compare_exchange_2(ptr, expected *uint16, desired uint16, successOrder, failureOrder uintptr) bool {
	exp := *expected
	old := doAtomicCAS16(ptr, exp, desired)
	return old == exp
}

func doAtomicSwap16(ptr *uint16, new uint16) uint16 {
	mask := lockAtomics()
	old := *ptr
	*ptr = new
	unlockAtomics(mask)
	return old
}

//export __sync_lock_test_and_set_2
func __sync_lock_test_and_set_2(ptr *uint16, new uint16) uint16 {
	return doAtomicSwap16(ptr, new)
}

//export __atomic_exchange_2
func __atomic_exchange_2(ptr *uint16, new uint16, ordering uintptr) uint16 {
	return doAtomicSwap16(ptr, new)
}

func doAtomicAdd16(ptr *uint16, value uint16) (old, new uint16) {
	mask := lockAtomics()
	old = *ptr
	new = old + value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_add_2
func __atomic_fetch_add_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	old, _ := doAtomicAdd16(ptr, value)
	return old
}

//export __sync_fetch_and_add_2
func __sync_fetch_and_add_2(ptr *uint16, value uint16) uint16 {
	old, _ := doAtomicAdd16(ptr, value)
	return old
}

//export __atomic_add_fetch_2
func __atomic_add_fetch_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	_, new := doAtomicAdd16(ptr, value)
	return new
}

func doAtomicSub16(ptr *uint16, value uint16) (old, new uint16) {
	mask := lockAtomics()
	old = *ptr
	new = old - value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_sub_2
func __atomic_fetch_sub_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	old, _ := doAtomicSub16(ptr, value)
	return old
}

//export __sync_fetch_and_sub_2
func __sync_fetch_and_sub_2(ptr *uint16, value uint16) uint16 {
	old, _ := doAtomicSub16(ptr, value)
	return old
}

//export __atomic_sub_fetch_2
func __atomic_sub_fetch_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	_, new := doAtomicSub16(ptr, value)
	return new
}

func doAtomicAnd16(ptr *uint16, value uint16) (old, new uint16) {
	mask := lockAtomics()
	old = *ptr
	new = old & value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_and_2
func __atomic_fetch_and_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	old, _ := doAtomicAnd16(ptr, value)
	return old
}

//export __sync_fetch_and_and_2
func __sync_fetch_and_and_2(ptr *uint16, value uint16) uint16 {
	old, _ := doAtomicAnd16(ptr, value)
	return old
}

//export __atomic_and_fetch_2
func __atomic_and_fetch_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	_, new := doAtomicAnd16(ptr, value)
	return new
}

func doAtomicOr16(ptr *uint16, value uint16) (old, new uint16) {
	mask := lockAtomics()
	old = *ptr
	new = old | value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_or_2
func __atomic_fetch_or_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	old, _ := doAtomicOr16(ptr, value)
	return old
}

//export __sync_fetch_and_or_2
func __sync_fetch_and_or_2(ptr *uint16, value uint16) uint16 {
	old, _ := doAtomicOr16(ptr, value)
	return old
}

//export __atomic_or_fetch_2
func __atomic_or_fetch_2(ptr *uint16, value uint16, ordering uintptr) uint16 {
	_, new := doAtomicOr16(ptr, value)
	return new
}

// 32-bit atomics.

//export __atomic_load_4
func __atomic_load_4(ptr *uint32, ordering uintptr) uint32 {
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		value := *ptr
		unlockAtomics(mask)
		return value
	}
	// The LLVM docs for this say that there is a val argument after the pointer.
	// That is a typo, and the GCC docs omit it.
	mask := lockAtomics()
	val := *ptr
	unlockAtomics(mask)
	return val
}

//export __atomic_store_4
func __atomic_store_4(ptr *uint32, val uint32, ordering uintptr) {
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		*ptr = val
		unlockAtomics(mask)
		return
	}
	mask := lockAtomics()
	*ptr = val
	unlockAtomics(mask)
}

func doAtomicCAS32(ptr *uint32, expected, desired uint32) uint32 {
	mask := lockAtomics()
	old := *ptr
	if old == expected {
		*ptr = desired
	}
	unlockAtomics(mask)
	return old
}

//export __sync_val_compare_and_swap_4
func __sync_val_compare_and_swap_4(ptr *uint32, expected, desired uint32) uint32 {
	return doAtomicCAS32(ptr, expected, desired)
}

//export __atomic_compare_exchange_4
func __atomic_compare_exchange_4(ptr, expected *uint32, desired uint32, successOrder, failureOrder uintptr) bool {
	exp := *expected
	old := doAtomicCAS32(ptr, exp, desired)
	return old == exp
}

func doAtomicSwap32(ptr *uint32, new uint32) uint32 {
	mask := lockAtomics()
	old := *ptr
	*ptr = new
	unlockAtomics(mask)
	return old
}

//export __sync_lock_test_and_set_4
func __sync_lock_test_and_set_4(ptr *uint32, new uint32) uint32 {
	return doAtomicSwap32(ptr, new)
}

//export __atomic_exchange_4
func __atomic_exchange_4(ptr *uint32, new uint32, ordering uintptr) uint32 {
	return doAtomicSwap32(ptr, new)
}

func doAtomicAdd32(ptr *uint32, value uint32) (old, new uint32) {
	mask := lockAtomics()
	old = *ptr
	new = old + value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_add_4
func __atomic_fetch_add_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		old := *ptr
		new := old + value
		*ptr = new
		unlockAtomics(mask)
		return old
	}
	old, _ := doAtomicAdd32(ptr, value)
	return old
}

//export __sync_fetch_and_add_4
func __sync_fetch_and_add_4(ptr *uint32, value uint32) uint32 {
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		old := *ptr
		new := old + value
		*ptr = new
		unlockAtomics(mask)
		return old
	}
	old, _ := doAtomicAdd32(ptr, value)
	return old
}

//export __atomic_add_fetch_4
func __atomic_add_fetch_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	if rp2040CoresAtomicFastPath {
		lockAtomics := func() interrupt.State {
			mask := interrupt.Disable()
			for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
			}
			atomicsSpinlockBarrier()
			return mask
		}
		mask := lockAtomics()
		old := *ptr
		new := old + value
		*ptr = new
		unlockAtomics(mask)
		return new
	}
	_, new := doAtomicAdd32(ptr, value)
	return new
}

func doAtomicSub32(ptr *uint32, value uint32) (old, new uint32) {
	mask := lockAtomics()
	old = *ptr
	new = old - value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_sub_4
func __atomic_fetch_sub_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	old, _ := doAtomicSub32(ptr, value)
	return old
}

//export __sync_fetch_and_sub_4
func __sync_fetch_and_sub_4(ptr *uint32, value uint32) uint32 {
	old, _ := doAtomicSub32(ptr, value)
	return old
}

//export __atomic_sub_fetch_4
func __atomic_sub_fetch_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	_, new := doAtomicSub32(ptr, value)
	return new
}

func doAtomicAnd32(ptr *uint32, value uint32) (old, new uint32) {
	mask := lockAtomics()
	old = *ptr
	new = old & value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_and_4
func __atomic_fetch_and_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	old, _ := doAtomicAnd32(ptr, value)
	return old
}

//export __sync_fetch_and_and_4
func __sync_fetch_and_and_4(ptr *uint32, value uint32) uint32 {
	old, _ := doAtomicAnd32(ptr, value)
	return old
}

//export __atomic_and_fetch_4
func __atomic_and_fetch_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	_, new := doAtomicAnd32(ptr, value)
	return new
}

func doAtomicOr32(ptr *uint32, value uint32) (old, new uint32) {
	mask := lockAtomics()
	old = *ptr
	new = old | value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_or_4
func __atomic_fetch_or_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	old, _ := doAtomicOr32(ptr, value)
	return old
}

//export __sync_fetch_and_or_4
func __sync_fetch_and_or_4(ptr *uint32, value uint32) uint32 {
	old, _ := doAtomicOr32(ptr, value)
	return old
}

//export __atomic_or_fetch_4
func __atomic_or_fetch_4(ptr *uint32, value uint32, ordering uintptr) uint32 {
	_, new := doAtomicOr32(ptr, value)
	return new
}

// 64-bit atomics.

//export __atomic_load_8
func __atomic_load_8(ptr *uint64, ordering uintptr) uint64 {
	// The LLVM docs for this say that there is a val argument after the pointer.
	// That is a typo, and the GCC docs omit it.
	mask := lockAtomics()
	val := *ptr
	unlockAtomics(mask)
	return val
}

//export __atomic_store_8
func __atomic_store_8(ptr *uint64, val uint64, ordering uintptr) {
	mask := lockAtomics()
	*ptr = val
	unlockAtomics(mask)
}

func doAtomicCAS64(ptr *uint64, expected, desired uint64) uint64 {
	mask := lockAtomics()
	old := *ptr
	if old == expected {
		*ptr = desired
	}
	unlockAtomics(mask)
	return old
}

//export __sync_val_compare_and_swap_8
func __sync_val_compare_and_swap_8(ptr *uint64, expected, desired uint64) uint64 {
	return doAtomicCAS64(ptr, expected, desired)
}

//export __atomic_compare_exchange_8
func __atomic_compare_exchange_8(ptr, expected *uint64, desired uint64, successOrder, failureOrder uintptr) bool {
	exp := *expected
	old := doAtomicCAS64(ptr, exp, desired)
	return old == exp
}

func doAtomicSwap64(ptr *uint64, new uint64) uint64 {
	mask := lockAtomics()
	old := *ptr
	*ptr = new
	unlockAtomics(mask)
	return old
}

//export __sync_lock_test_and_set_8
func __sync_lock_test_and_set_8(ptr *uint64, new uint64) uint64 {
	return doAtomicSwap64(ptr, new)
}

//export __atomic_exchange_8
func __atomic_exchange_8(ptr *uint64, new uint64, ordering uintptr) uint64 {
	return doAtomicSwap64(ptr, new)
}

func doAtomicAdd64(ptr *uint64, value uint64) (old, new uint64) {
	mask := lockAtomics()
	old = *ptr
	new = old + value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_add_8
func __atomic_fetch_add_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	old, _ := doAtomicAdd64(ptr, value)
	return old
}

//export __sync_fetch_and_add_8
func __sync_fetch_and_add_8(ptr *uint64, value uint64) uint64 {
	old, _ := doAtomicAdd64(ptr, value)
	return old
}

//export __atomic_add_fetch_8
func __atomic_add_fetch_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	_, new := doAtomicAdd64(ptr, value)
	return new
}

func doAtomicSub64(ptr *uint64, value uint64) (old, new uint64) {
	mask := lockAtomics()
	old = *ptr
	new = old - value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_sub_8
func __atomic_fetch_sub_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	old, _ := doAtomicSub64(ptr, value)
	return old
}

//export __sync_fetch_and_sub_8
func __sync_fetch_and_sub_8(ptr *uint64, value uint64) uint64 {
	old, _ := doAtomicSub64(ptr, value)
	return old
}

//export __atomic_sub_fetch_8
func __atomic_sub_fetch_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	_, new := doAtomicSub64(ptr, value)
	return new
}

func doAtomicAnd64(ptr *uint64, value uint64) (old, new uint64) {
	mask := lockAtomics()
	old = *ptr
	new = old & value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_and_8
func __atomic_fetch_and_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	old, _ := doAtomicAnd64(ptr, value)
	return old
}

//export __sync_fetch_and_and_8
func __sync_fetch_and_and_8(ptr *uint64, value uint64) uint64 {
	old, _ := doAtomicAnd64(ptr, value)
	return old
}

//export __atomic_and_fetch_8
func __atomic_and_fetch_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	_, new := doAtomicAnd64(ptr, value)
	return new
}

func doAtomicOr64(ptr *uint64, value uint64) (old, new uint64) {
	mask := lockAtomics()
	old = *ptr
	new = old | value
	*ptr = new
	unlockAtomics(mask)
	return old, new
}

//export __atomic_fetch_or_8
func __atomic_fetch_or_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	old, _ := doAtomicOr64(ptr, value)
	return old
}

//export __sync_fetch_and_or_8
func __sync_fetch_and_or_8(ptr *uint64, value uint64) uint64 {
	old, _ := doAtomicOr64(ptr, value)
	return old
}

//export __atomic_or_fetch_8
func __atomic_or_fetch_8(ptr *uint64, value uint64, ordering uintptr) uint64 {
	_, new := doAtomicOr64(ptr, value)
	return new
}

// Generic atomics.

// LLVM calls these for an atomic that is not aligned to its size.
// See https://gcc.gnu.org/wiki/Atomic/GCCMM/LIbrary
//
//export __atomic_load
func __atomic_load(size uintptr, ptr, ret unsafe.Pointer, ordering uintptr) {
	mask := lockAtomics()
	memcpy(ret, ptr, size)
	unlockAtomics(mask)
}

//export __atomic_store
func __atomic_store(size uintptr, ptr, val unsafe.Pointer, ordering uintptr) {
	mask := lockAtomics()
	memcpy(ptr, val, size)
	unlockAtomics(mask)
}
