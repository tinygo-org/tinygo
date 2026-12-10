//go:build !scheduler.cores && !scheduler.threads

package runtime

var singleRand = randState{X64: 1, X32: 1}

func currentRand() *randState {
	return &singleRand
}

func initRandState(r uint64) {
	singleRand.X64 = r | 1 // protect against 0
	singleRand.X32 = uint32(singleRand.X64)
}
