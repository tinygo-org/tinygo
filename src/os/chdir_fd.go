//go:build (darwin || (linux && !baremetal && !wasm_unknown && !nintendoswitch)) && !tinygo.wasi

package os

import "syscall"

// openDir is empty here, File.Chdir uses fchdir.
type openDir struct{}

func (f *File) fchdir() error {
	fd := f.Fd()
	if fd == ^uintptr(0) {
		return syscall.EBADF
	}
	return syscall.Fchdir(int(fd))
}
