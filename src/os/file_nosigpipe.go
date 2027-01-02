//go:build !(darwin || (linux && !baremetal && !tinygo.wasm))

package os

func epipecheck(file *File, e error) {}
