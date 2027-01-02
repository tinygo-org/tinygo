package main

import (
	"os"
	"unsafe"
)

var addr = uintptr(16)

//go:noinline
func load() int {
	return *(*int)(unsafe.Pointer(addr))
}

func main() {
	if len(os.Args) > 1 {
		defer println("deferred")
		println(*(*int)(unsafe.Pointer(addr)))
		return
	}
	defer func() {
		println("recovered:", recover() != nil)
	}()
	println(load())
}
