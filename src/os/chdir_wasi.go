//go:build tinygo.wasi

package os

import (
	"path"
	"syscall"
)

// openDir records the working directory at open time since WASI has no fchdir.
// Go does the same in internal/poll/fd_wasip1.go.
type openDir struct{ cwd string }

func (f *File) setOpenDir() {
	f.dir.cwd, _ = syscall.Getwd()
}

func (f *File) fchdir() error {
	name := f.name
	if !path.IsAbs(name) {
		name = path.Join(f.dir.cwd, name)
	}
	return syscall.Chdir(fixLongPath(name))
}
