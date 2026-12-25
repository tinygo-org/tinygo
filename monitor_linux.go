//go:build linux

package main

import (
	"github.com/mattn/go-tty"
	"golang.org/x/sys/unix"
)

func flushTTYInput(t *tty.TTY) {
	_ = unix.IoctlSetInt(int(t.Input().Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
