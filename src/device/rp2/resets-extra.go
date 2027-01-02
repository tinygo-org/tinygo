// Hand created file. DO NOT DELETE.

//go:build rp2 && (rp2040 || rp2350)

package rp2

// ResetBlocks puts the blocks in bits into reset.
func ResetBlocks(bits uint32) {
	AtomicSet(&RESETS.RESET, bits)
}

// UnresetBlocksWait takes the blocks in bits out of reset.
// It waits until at least one of them is ready.
func UnresetBlocksWait(bits uint32) {
	AtomicClear(&RESETS.RESET, bits)
	for !RESETS.RESET_DONE.HasBits(bits) {
	}
}
