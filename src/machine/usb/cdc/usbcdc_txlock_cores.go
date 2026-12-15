//go:build scheduler.cores

package cdc

import (
	"runtime/interrupt"
	"sync/atomic"
)

// txLock lets one writer at a time put into tx, which has a single producer.
var txLock atomic.Uint32

// lockTx waits for txLock. An interrupt handler, such as one that panics,
// writes without it because the writer it interrupted may hold it.
func lockTx() bool {
	if interrupt.In() {
		return false
	}
	for !txLock.CompareAndSwap(0, 1) {
		gosched()
	}
	return true
}

func unlockTx(locked bool) {
	if locked {
		txLock.Store(0)
	}
}
