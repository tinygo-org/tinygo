//go:build tinygo.memprofile && !((gc.conservative || gc.precise) && ((((darwin && scheduler.threads) || linux) && !baremetal) || (tinygo.wasm && tinygo.shadowstack)))

package pprof

import (
	"errors"
	"io"
	"runtime"
)

// The heap profiler is not built for this target, collector or flags, so
// say what is missing instead of writing an empty profile.
func errNoMemProfile() error {
	if runtime.GOARCH == "wasm" {
		return errors.New("runtime/pprof: heap profiles on wasm need -memprofile-stacks and -gc=precise or -gc=conservative")
	}
	if runtime.GOOS == "darwin" {
		return errors.New("runtime/pprof: heap profiles on darwin need -scheduler=threads and -gc=precise or -gc=conservative")
	}
	return errors.New("runtime/pprof: heap profiles need -gc=precise or -gc=conservative on linux or darwin")
}

// WriteHeapProfile is shorthand for Lookup("heap").WriteTo(w, 0).
func WriteHeapProfile(w io.Writer) error {
	return errNoMemProfile()
}

func writeHeap(w io.Writer, debug int, defaultSampleType string) error {
	return errNoMemProfile()
}
