//go:build rp2350

package machine

import (
	"device/rp"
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
	for rp.SIO.SPINLOCK25.Get() == 0 {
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

	rp.SIO.SPINLOCK25.Set(0)
	interrupt.Restore(state)
	return val, ok
}

// trngPoll starts the TRNG if needed and copies a finished block into
// trngWords. Reading EHR_DATA5 starts the next block.
func trngPoll() {
	if !resets.RESET_DONE.HasBits(rp.RESETS_RESET_TRNG) {
		unresetBlockWait(rp.RESETS_RESET_TRNG)
	}

	isr := rp.TRNG.RNG_ISR.Get()
	if isr&rp.TRNG_RNG_ISR_AUTOCORR_ERR != 0 {
		// The TRNG stops until it is reset (datasheet table 1374).
		resetBlock(rp.RESETS_RESET_TRNG)
		unresetBlockWait(rp.RESETS_RESET_TRNG)
		return
	}
	if isr&(rp.TRNG_RNG_ISR_CRNGT_ERR|rp.TRNG_RNG_ISR_VN_ERR) != 0 {
		rp.TRNG.RNG_ICR.Set(rp.TRNG_RNG_ICR_CRNGT_ERR | rp.TRNG_RNG_ICR_VN_ERR)
	}

	if rp.TRNG.RND_SOURCE_ENABLE.Get() == 0 {
		rp.TRNG.TRNG_DEBUG_CONTROL.Set(0)
		rp.TRNG.TRNG_CONFIG.Set(0)
		rp.TRNG.SAMPLE_CNT1.Set(trngSampleCount)
		rp.TRNG.RNG_ICR.Set(rp.TRNG_RNG_ICR_EHR_VALID)
		rp.TRNG.RND_SOURCE_ENABLE.Set(rp.TRNG_RND_SOURCE_ENABLE_RND_SRC_EN)
		return
	}

	if rp.TRNG.TRNG_VALID.Get()&rp.TRNG_TRNG_VALID_EHR_VALID == 0 {
		return
	}
	trngWords[0] = rp.TRNG.EHR_DATA0.Get()
	trngWords[1] = rp.TRNG.EHR_DATA1.Get()
	trngWords[2] = rp.TRNG.EHR_DATA2.Get()
	trngWords[3] = rp.TRNG.EHR_DATA3.Get()
	trngWords[4] = rp.TRNG.EHR_DATA4.Get()
	trngWords[5] = rp.TRNG.EHR_DATA5.Get()
	rp.TRNG.RNG_ICR.Set(rp.TRNG_RNG_ICR_EHR_VALID)
	trngCount = uint8(len(trngWords))
}
