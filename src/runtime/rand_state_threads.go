//go:build scheduler.threads

package runtime

import (
	"internal/task"
	"sync/atomic"
)

// threadRandBase is set once at startup. threadRandCount numbers the threads
// that have asked for a state, so each one is seeded differently.
var (
	threadRandBase  uint64
	threadRandCount atomic.Uint32
)

// currentRand returns the state of the current thread, seeding it on first use.
func currentRand() *randState {
	r := task.Current().Rand()
	if r.X64 == 0 {
		// Xorshift never reaches 0 once seeded.
		n := uint64(threadRandCount.Add(1))
		x := splitmix64(threadRandBase + n*0x9e3779b97f4a7c15)
		r.X64 = x | 1 // protect against 0
		r.X32 = uint32(r.X64)
	}
	return r
}

func initRandState(r uint64) {
	threadRandBase = r
}
