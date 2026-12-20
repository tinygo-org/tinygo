//go:build esp32c5 || esp32c6

package rmt

import (
	"device/esp"
	"runtime/interrupt"
)

// RMT RAM base (IDF soc/esp32c6/ld/esp32c6.peripherals.ld RMTMEM, same on C5).
const memBase = 0x60006400

const clockFreq = 80_000_000

var (
	Channel0 = &Channel{ch: 0}
	Channel1 = &Channel{ch: 1}
)

var channels = [...]*Channel{Channel0, Channel1}

// The group clock is in PCR (IDF hal/esp32c6/include/hal/rmt_ll.h).
func enableClock() {
	esp.PCR.SetRMT_CONF_RMT_CLK_EN(1)
	esp.PCR.SetRMT_CONF_RMT_RST_EN(1)
	esp.PCR.SetRMT_CONF_RMT_RST_EN(0)
	esp.PCR.SetRMT_SCLK_CONF_SCLK_DIV_NUM(0)
	esp.PCR.SetRMT_SCLK_CONF_SCLK_DIV_A(0)
	esp.PCR.SetRMT_SCLK_CONF_SCLK_DIV_B(1)
	esp.PCR.SetRMT_SCLK_CONF_SCLK_SEL(clockSelPLL80M)
	esp.PCR.SetRMT_SCLK_CONF_SCLK_EN(1)
	memPowerByPMU()
}

func enableInterrupt() {
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_RMT].Set(intrMap)
	interrupt.New(cpuInterruptFromRMT, func(interrupt.Interrupt) {
		handleInterrupt()
	}).Enable()
}
