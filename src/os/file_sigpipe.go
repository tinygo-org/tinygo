//go:build darwin || (linux && !baremetal && !tinygo.wasm && !nintendoswitch)

package os

import (
	"errors"
	"syscall"
)

// sigpipe is implemented in package runtime.
func sigpipe()

// epipecheck makes a failed write to descriptor 1 or 2 end the process with
// SIGPIPE, as in Go. Other descriptors return EPIPE.
func epipecheck(file *File, e error) {
	if errors.Is(e, syscall.EPIPE) && (file.Fd() == 1 || file.Fd() == 2) {
		sigpipe()
	}
}
