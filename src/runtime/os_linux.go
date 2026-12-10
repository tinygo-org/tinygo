//go:build !baremetal && !nintendoswitch && !wasm_unknown && !wasip2 && !wasip3

package runtime

// This file is for systems that are _actually_ Linux (not systems that pretend
// to be Linux, like baremetal systems).

import (
	"internal/byteorder"
	"unsafe"
)

const GOOS = "linux"

const zeroSizeAllocPtr uintptr = 16 // part of the first protected page

const (
	// See https://github.com/torvalds/linux/blob/master/include/uapi/asm-generic/mman-common.h
	flag_PROT_READ     = 0x1
	flag_PROT_WRITE    = 0x2
	flag_MAP_PRIVATE   = 0x2
	flag_MAP_ANONYMOUS = linux_MAP_ANONYMOUS // different on alpha, hppa, mips, xtensa
)

// Source: https://github.com/torvalds/linux/blob/master/include/uapi/linux/time.h
const (
	clock_REALTIME      = 0
	clock_MONOTONIC_RAW = 4
)

const (
	sig_SIGBUS  = linux_SIGBUS
	sig_SIGFPE  = linux_SIGFPE
	sig_SIGILL  = linux_SIGILL
	sig_SIGSEGV = linux_SIGSEGV
)

// int *__errno_location(void);
//
//export __errno_location
func libc_errno_location() *int32

//export getpagesize
func libc_getpagesize() int

//go:linkname syscall_Getpagesize syscall.Getpagesize
func syscall_Getpagesize() int {
	return libc_getpagesize()
}

func osRand() (n uint64, ok bool) {
	read := libc_getrandom(unsafe.Pointer(&n), 8, 0)
	if read != 8 {
		return 0, false
	}
	return n, true
}

// startupRand reads the 16 random bytes the kernel passes in AT_RANDOM.
//
//go:noheap
func startupRand() (uint64, bool) {
	b := libc_getauxval(_AT_RANDOM)
	if b == nil {
		return 0, false
	}
	return byteorder.LEUint64(b[:8]), true
}

// AT_RANDOM from include/uapi/linux/auxvec.h, see getauxval(3).
const _AT_RANDOM = 25

// unsigned long getauxval(unsigned long type);
//
//export getauxval
func libc_getauxval(typ uintptr) *[16]byte

// ssize_t getrandom(void buf[.buflen], size_t buflen, unsigned int flags);
//
//export getrandom
func libc_getrandom(buf unsafe.Pointer, buflen uintptr, flags uint32) uint32

// int fcntl(int fd, int cmd, int arg);
//
//export fcntl
func libc_fcntl(fd int, cmd int, arg int) (ret int)

func fcntl(fd int32, cmd int32, arg int32) (ret int32, errno int32) {
	ret = int32(libc_fcntl(int(fd), int(cmd), int(arg)))
	errno = *libc_errno_location()
	return
}

//go:linkname syscall_RawSyscall6 syscall.RawSyscall6
func syscall_RawSyscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr)

//go:linkname syscall_rawVforkSyscall syscall.rawVforkSyscall
func syscall_rawVforkSyscall(trap, a1, a2, a3 uintptr) (r1, err uintptr) {
	// Clear CLONE_VFORK|CLONE_VM (0x4100) from linux/sched.h so the child gets
	// a copy-on-write stack instead of sharing the parent stack frame.
	const cloneVforkVM = 0x4100
	sysClone := uintptr(120)
	sysClone3 := uintptr(435)
	switch GOARCH {
	case "amd64":
		sysClone = 56
	case "arm64", "riscv64", "loong64":
		sysClone = 220
	case "mips", "mipsle":
		sysClone = 4120
		sysClone3 = 4435
	case "mips64", "mips64le":
		sysClone = 5055
		sysClone3 = 5435
	}
	if trap == sysClone3 && a1 != 0 {
		*(*uint64)(unsafe.Pointer(a1)) &^= cloneVforkVM
	} else if trap == sysClone {
		a1 &^= cloneVforkVM
	}
	r1, _, err = syscall_RawSyscall6(trap, a1, a2, a3, 0, 0, 0)
	if err != 0 {
		return ^uintptr(0), err
	}
	return r1, 0
}
