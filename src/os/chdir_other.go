//go:build !tinygo.wasi

package os

func (f *File) setOpenDir() {}
