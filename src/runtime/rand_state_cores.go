//go:build scheduler.cores

package runtime

var coreRand [numCPU]randState

func currentRand() *randState {
	return &coreRand[currentCPU()]
}

// initRandState gives every core a different cheap seed.
func initRandState(r uint64) {
	for i := range coreRand {
		x := splitmix64(r + uint64(i+1)*0x9e3779b97f4a7c15)
		coreRand[i].X64 = x | 1 // protect against 0
		coreRand[i].X32 = uint32(coreRand[i].X64)
	}
}
