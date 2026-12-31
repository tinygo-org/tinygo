//go:build !go1.28

package runtime

import "unsafe"

// The first two fields match time.Timer and time.Ticker, so the time package
// can use a timeTimer as-is.
type timeTimer struct {
	c         unsafe.Pointer // <-chan time.Time
	initTimer bool
	timer
}

func (t *timeTimer) markInitialized() {
	t.initTimer = true
}
