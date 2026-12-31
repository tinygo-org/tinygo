//go:build wasip2

package syscall

// The TinyGo build of wasi-libc does not contain the mmap emulation.

func Mmap(fd int, offset int64, length int, prot int, flags int) (data []byte, err error) {
	return nil, ENOSYS
}

func Munmap(b []byte) (err error) {
	return ENOSYS
}

func Mprotect(b []byte, prot int) (err error) {
	return ENOSYS
}
