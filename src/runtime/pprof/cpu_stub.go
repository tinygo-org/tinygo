//go:build !darwin

package pprof

import (
	"errors"
	"io"
)

func StartCPUProfile(w io.Writer) error {
	return errors.New("cpu profiling is not supported on this target")
}

func StopCPUProfile() {
}
