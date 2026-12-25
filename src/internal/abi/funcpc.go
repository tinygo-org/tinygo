package abi

import "unsafe"

// FuncPCABI0 is present to satisfy the expectation of some programs (in
// particular internal/syscall/unix on MacOS). It does not have an
// implementation, because TinyGo doesn't use ABI0 (it uses a C-like calling
// convention). Calls to FuncPCABI0 however are treated specially by the
// compiler when compiling for MacOS.
func FuncPCABI0(f any) uintptr

// FuncPCABIInternal returns the code pointer of the func value in f.
func FuncPCABIInternal(f any) uintptr {
	type iface struct {
		typecode unsafe.Pointer
		value    unsafe.Pointer
	}
	type funcValue struct {
		context unsafe.Pointer
		code    unsafe.Pointer
	}
	fn := (*funcValue)((*iface)(unsafe.Pointer(&f)).value)
	return uintptr(fn.code)
}
