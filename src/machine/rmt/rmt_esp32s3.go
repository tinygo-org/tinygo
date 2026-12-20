//go:build esp32s3

package rmt

import (
	"device/esp"
	"runtime/interrupt"
)

// RMT RAM base (IDF soc/esp32s3/ld/esp32s3.peripherals.ld RMTMEM).
const memBase = 0x60016800

// APB_CLK, SCLK_SEL 1 (IDF hal/esp32s3/include/hal/rmt_ll.h).
const clockFreq = 80_000_000

// Line 4 is a free level 1 interrupt (ESP32-S3 TRM, table "CPU Interrupts").
const cpuInterruptFromRMT = 4

// RMT_SIG_OUT0 to 3 (IDF soc/esp32s3/include/soc/gpio_sig_map.h).
var signalOut = [...]uint32{81, 82, 83, 84}

var (
	Channel0 = &Channel{ch: 0}
	Channel1 = &Channel{ch: 1}
	Channel2 = &Channel{ch: 2}
	Channel3 = &Channel{ch: 3}
)

var channels = [...]*Channel{Channel0, Channel1, Channel2, Channel3}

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
