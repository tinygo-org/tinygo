//go:build (gc.conservative || gc.precise) && !(((darwin || linux) && !baremetal) || (tinygo.wasm && tinygo.shadowstack))

package runtime

// Stubs for the allocator hooks on targets without memory profiling. They are
// unreachable, as memProfileEnabled is false.

import "unsafe"

var memProfileTableLayout unsafe.Pointer

const memProfileLive = 0

func memProfileCount(size uintptr) bool { return false }

func memProfileAlloc(ptr unsafe.Pointer, size uintptr) {}

func memProfileSampled(head gcBlock) bool { return false }

func memProfileFree(head gcBlock) {}

func memProfileFlush() {}
