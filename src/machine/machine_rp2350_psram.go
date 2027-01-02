//go:build rp2350 && machine.psram

package machine

import (
	"device/rp2"
	"runtime/interrupt"
)

// initPSRAM maps the PSRAM on psramCSPin into QMI window 1. It returns false
// if no chip answers. It must run after clocks.init, as the timing assumes cpuFreq.
//
//go:linkname initPSRAM runtime.machineInitPSRAM
func initPSRAM() bool {
	rp2.GPIOSetFunction(uint8(psramCSPin), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_XIP_CS1)
	state := interrupt.Disable()
	ok := psramSetup()
	interrupt.Restore(state)
	return ok
}

// APS6404L timing at the 150MHz clk_sys, based on psram_init in MicroPython
// ports/rp2/rp2_psram.c.
const (
	psramClkdiv  = (cpuFreq + 133*MHz - 1) / (133 * MHz)
	psramRxdelay = psramClkdiv
	// Chip select may be held for at most 8us, in units of 64 clk_sys cycles.
	psramMaxSelect = 8 * cpuFreq / MHz / 64
	// Chip select must be released for at least 18ns.
	psramMinDeselect = (18*cpuFreq/MHz+999)/1000 - (psramClkdiv+1)/2
)

// psramSetup runs from RAM because QMI direct mode stalls XIP accesses to flash.
//
//go:section .ramfuncs
func psramSetup() bool {
	qmi := rp2.QMI
	qmi.DIRECT_CSR.Set(30<<rp2.QMI_DIRECT_CSR_CLKDIV_Pos | rp2.QMI_DIRECT_CSR_EN)
	for qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_BUSY) {
	}

	// Leave QPI mode in case it is still enabled from before a reset.
	qmi.DIRECT_CSR.SetBits(rp2.QMI_DIRECT_CSR_ASSERT_CS1N)
	qmi.DIRECT_TX.Set(rp2.QMI_DIRECT_TX_OE | rp2.QMI_DIRECT_TX_IWIDTH_Q<<rp2.QMI_DIRECT_TX_IWIDTH_Pos | 0xf5)
	for qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_BUSY) {
	}
	qmi.DIRECT_RX.Get()
	qmi.DIRECT_CSR.ClearBits(rp2.QMI_DIRECT_CSR_ASSERT_CS1N)

	// Read ID: command, 3 address bytes, MFID, KGD.
	qmi.DIRECT_CSR.SetBits(rp2.QMI_DIRECT_CSR_ASSERT_CS1N)
	var kgd uint32
	for i := 0; i < 6; i++ {
		tx := uint32(0xff)
		if i == 0 {
			tx = 0x9f
		}
		qmi.DIRECT_TX.Set(tx)
		for !qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_TXEMPTY) {
		}
		for qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_BUSY) {
		}
		kgd = qmi.DIRECT_RX.Get() & 0xff
	}
	qmi.DIRECT_CSR.ClearBits(rp2.QMI_DIRECT_CSR_ASSERT_CS1N | rp2.QMI_DIRECT_CSR_EN)

	if kgd != 0x5d {
		return false
	}

	// Enable QPI mode.
	qmi.DIRECT_CSR.Set(10<<rp2.QMI_DIRECT_CSR_CLKDIV_Pos | rp2.QMI_DIRECT_CSR_EN | rp2.QMI_DIRECT_CSR_AUTO_CS1N)
	for qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_BUSY) {
	}
	qmi.DIRECT_TX.Set(rp2.QMI_DIRECT_TX_NOPUSH | 0x35)
	for qmi.DIRECT_CSR.HasBits(rp2.QMI_DIRECT_CSR_BUSY) {
	}

	qmi.M1_TIMING.Set(1<<rp2.QMI_M1_TIMING_COOLDOWN_Pos |
		rp2.QMI_M1_TIMING_PAGEBREAK_1024<<rp2.QMI_M1_TIMING_PAGEBREAK_Pos |
		psramMaxSelect<<rp2.QMI_M1_TIMING_MAX_SELECT_Pos |
		psramMinDeselect<<rp2.QMI_M1_TIMING_MIN_DESELECT_Pos |
		psramRxdelay<<rp2.QMI_M1_TIMING_RXDELAY_Pos |
		psramClkdiv<<rp2.QMI_M1_TIMING_CLKDIV_Pos)

	// Quad 0xEB read with 6 dummy clocks, quad 0x38 write.
	const quad = rp2.QMI_M1_RFMT_PREFIX_WIDTH_Q<<rp2.QMI_M1_RFMT_PREFIX_WIDTH_Pos |
		rp2.QMI_M1_RFMT_ADDR_WIDTH_Q<<rp2.QMI_M1_RFMT_ADDR_WIDTH_Pos |
		rp2.QMI_M1_RFMT_SUFFIX_WIDTH_Q<<rp2.QMI_M1_RFMT_SUFFIX_WIDTH_Pos |
		rp2.QMI_M1_RFMT_DUMMY_WIDTH_Q<<rp2.QMI_M1_RFMT_DUMMY_WIDTH_Pos |
		rp2.QMI_M1_RFMT_DATA_WIDTH_Q<<rp2.QMI_M1_RFMT_DATA_WIDTH_Pos |
		rp2.QMI_M1_RFMT_PREFIX_LEN_8<<rp2.QMI_M1_RFMT_PREFIX_LEN_Pos
	qmi.M1_RFMT.Set(quad | 6<<rp2.QMI_M1_RFMT_DUMMY_LEN_Pos)
	qmi.M1_RCMD.Set(0xeb)
	qmi.M1_WFMT.Set(quad)
	qmi.M1_WCMD.Set(0x38)

	qmi.DIRECT_CSR.Set(0)
	rp2.XIP_CTRL.CTRL.SetBits(rp2.XIP_CTRL_CTRL_WRITABLE_M1)
	return true
}
