//go:build rp2350

package machine

import (
	"device/rp2"
	"runtime/interrupt"
)

// Datasheet section 12.12.2 suggests 20-25, but at 150 MHz that fails the
// autocorrelation test almost every time. 200 never failed on a Pico 2 W.
const trngSampleCount = 200

var (
	trngWords [6]uint32
	trngCount uint8
)

// GetRNG returns 32 bits of random data from the TRNG.
//
// It is safe to call from multiple goroutines and from both cores.
func GetRNG() (uint32, error) {
	for {
		if val, ok := trngTryGet(); ok {
			return val, nil
		}
	}
}

// trngTryGet keeps interrupts off only briefly, since one 192 bit block takes
// about 2 ms and sometimes much longer (RP2350 datasheet section 12.12.4).
func trngTryGet() (uint32, bool) {
	state := interrupt.Disable()
	// Spinlock 25 is not affected by RP2350-E2 (datasheet section D.9.2).
	for rp2.SIO.SPINLOCK[25].Get() == 0 {
	}

	if trngCount == 0 {
		trngPoll()
	}
	var val uint32
	ok := trngCount > 0
	if ok {
		trngCount--
		val = trngWords[trngCount]
		trngWords[trngCount] = 0
	}

	rp2.SIO.SPINLOCK[25].Set(0)
	interrupt.Restore(state)
	return val, ok
}

// trngPoll starts the TRNG if needed and copies a finished block into
// trngWords. Reading EHR_DATA[5] starts the next block.
func trngPoll() {
	if !rp2.RESETS.RESET_DONE.HasBits(rp2.RESETS_RESET_TRNG) {
		rp2.UnresetBlocksWait(rp2.RESETS_RESET_TRNG)
	}

	isr := rp2.TRNG.RNG_ISR.Get()
	if isr&rp2.TRNG_RNG_ISR_AUTOCORR_ERR != 0 {
		// The TRNG stops until it is reset (datasheet table 1374).
		rp2.ResetBlocks(rp2.RESETS_RESET_TRNG)
		rp2.UnresetBlocksWait(rp2.RESETS_RESET_TRNG)
		return
	}
	if isr&(rp2.TRNG_RNG_ISR_CRNGT_ERR|rp2.TRNG_RNG_ISR_VN_ERR) != 0 {
		rp2.TRNG.RNG_ICR.Set(rp2.TRNG_RNG_ICR_CRNGT_ERR | rp2.TRNG_RNG_ICR_VN_ERR)
	}

	if rp2.TRNG.RND_SOURCE_ENABLE.Get() == 0 {
		rp2.TRNG.TRNG_DEBUG_CONTROL.Set(0)
		rp2.TRNG.TRNG_CONFIG.Set(0)
		rp2.TRNG.SAMPLE_CNT1.Set(trngSampleCount)
		rp2.TRNG.RNG_ICR.Set(rp2.TRNG_RNG_ICR_EHR_VALID)
		rp2.TRNG.RND_SOURCE_ENABLE.Set(rp2.TRNG_RND_SOURCE_ENABLE_RND_SRC_EN)
		return
	}

	if rp2.TRNG.TRNG_VALID.Get()&rp2.TRNG_TRNG_VALID_EHR_VALID == 0 {
		return
	}
	for i := range trngWords {
		trngWords[i] = rp2.TRNG.EHR_DATA[i].Get()
	}
	rp2.TRNG.RNG_ICR.Set(rp2.TRNG_RNG_ICR_EHR_VALID)
	trngCount = uint8(len(trngWords))
}
