//go:build esp32c3

package rmt

import (
	"device/esp"
	"runtime/interrupt"
)

// RMT RAM base (IDF soc/esp32c3/ld/esp32c3.peripherals.ld RMTMEM).
const memBase = 0x60016400

// APB_CLK, SCLK_SEL 1 (IDF hal/esp32c3/include/hal/rmt_ll.h).
const clockFreq = 80_000_000

const cpuInterruptFromRMT = 12

// RMT_SIG_OUT0 and 1 (IDF soc/esp32c3/include/soc/gpio_sig_map.h).
var signalOut = [...]uint32{51, 52}

var (
	Channel0 = &Channel{ch: 0}
	Channel1 = &Channel{ch: 1}
)

var channels = [...]*Channel{Channel0, Channel1}

func enableClock() {
	esp.SYSTEM.SetPERIP_CLK_EN0_RMT_CLK_EN(1)
	esp.SYSTEM.SetPERIP_RST_EN0_RMT_RST(1)
	esp.SYSTEM.SetPERIP_RST_EN0_RMT_RST(0)
	esp.RMT.SetSYS_CONF_SCLK_DIV_NUM(0)
	esp.RMT.SetSYS_CONF_SCLK_DIV_A(0)
	esp.RMT.SetSYS_CONF_SCLK_DIV_B(1)
	esp.RMT.SetSYS_CONF_SCLK_SEL(1)
	esp.RMT.SetSYS_CONF_SCLK_ACTIVE(1)
}

func enableInterrupt() {
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_RMT].Set(cpuInterruptFromRMT)
	interrupt.New(cpuInterruptFromRMT, func(interrupt.Interrupt) {
		handleInterrupt()
	}).Enable()
}
