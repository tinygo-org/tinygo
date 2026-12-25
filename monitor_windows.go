//go:build windows

package main

import (
	"github.com/mattn/go-tty"
	"golang.org/x/sys/windows"
)

func flushTTYInput(t *tty.TTY) {
	_ = windows.FlushConsoleInputBuffer(windows.Handle(t.Input().Fd()))
}
