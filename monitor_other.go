//go:build !darwin && !freebsd && !openbsd && !linux && !windows

package main

import "github.com/mattn/go-tty"

func flushTTYInput(t *tty.TTY) {}
