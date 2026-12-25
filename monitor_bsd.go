//go:build darwin || freebsd || openbsd

package main

import (
	"github.com/mattn/go-tty"
	"golang.org/x/sys/unix"
)

func flushTTYInput(t *tty.TTY) {
	_ = unix.IoctlSetPointerInt(int(t.Input().Fd()), unix.TIOCFLUSH, unix.TCIFLUSH)
}
