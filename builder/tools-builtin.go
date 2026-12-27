//go:build byollvm

package builder

import (
	"errors"
	"slices"
	"unsafe"
)

/*
#cgo CXXFLAGS: -fno-rtti
#include <stdbool.h>
#include <stdlib.h>
bool tinygo_clang_driver(int argc, char **argv);
bool tinygo_link(int argc, char **argv);
*/
import "C"

const hasBuiltinTools = true

// RunTool runs the given tool (such as clang).
//
// This version actually runs the tools because TinyGo was compiled while
// linking statically with LLVM (with the byollvm build tag).
//
// Unlike the clang command, clang accepts more than one "-o object source" at
// the end of its arguments. The other arguments apply to every source.
func RunTool(tool string, args ...string) error {
	if i := slices.Index(args, "-o"); tool == "clang" && i >= 0 {
		flags, files := args[:i], args[i:]
		for len(files) > 3 && files[3] == "-o" {
			err := runTool(tool, slices.Concat(flags, files[:3]))
			if err != nil {
				return err
			}
			files = files[3:]
		}
		args = slices.Concat(flags, files)
	}
	return runTool(tool, args)
}

func runTool(tool string, args []string) error {
	args = append([]string{tool}, args...)

	var cflag *C.char
	buf := C.calloc(C.size_t(len(args)), C.size_t(unsafe.Sizeof(cflag)))
	defer C.free(buf)
	cflags := unsafe.Slice((**C.char)(buf), len(args))
	for i, flag := range args {
		cflag := C.CString(flag)
		cflags[i] = cflag
		defer C.free(unsafe.Pointer(cflag))
	}

	var ok C.bool
	switch tool {
	case "clang":
		ok = C.tinygo_clang_driver(C.int(len(args)), (**C.char)(buf))
	case "ld.lld", "wasm-ld":
		ok = C.tinygo_link(C.int(len(args)), (**C.char)(buf))
	default:
		return errors.New("unknown tool: " + tool)
	}
	if !ok {
		return errors.New("failed to run tool: " + tool)
	}
	return nil
}
