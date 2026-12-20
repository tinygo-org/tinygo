//go:build esp32

package rmt

import (
	"device/esp"
	"runtime/interrupt"
)

// 64 words per channel block (IDF soc/esp32/include/soc/soc_caps.h
// SOC_RMT_MEM_WORDS_PER_CHANNEL).
const memWords = 64

// RMT RAM base (IDF soc/esp32/ld/esp32.peripherals.ld RMTMEM).
const memBase = 0x3ff56800

// APB_CLK with REF_ALWAYS_ON set (IDF hal/esp32/include/hal/rmt_ll.h).
const clockFreq = 80_000_000

// Line 4 is a free level 1 interrupt (ESP32 TRM, table "CPU Interrupts").
const cpuInterruptFromRMT = 4

// RMT_SIG_OUT0 to 7 (IDF soc/esp32/include/soc/gpio_sig_map.h).
var signalOut = [...]uint32{87, 88, 89, 90, 91, 92, 93, 94}

var (
	Channel0 = &Channel{ch: 0}
	Channel1 = &Channel{ch: 1}
	Channel2 = &Channel{ch: 2}
	Channel3 = &Channel{ch: 3}
	Channel4 = &Channel{ch: 4}
	Channel5 = &Channel{ch: 5}
	Channel6 = &Channel{ch: 6}
	Channel7 = &Channel{ch: 7}
)

var channels = [...]*Channel{Channel0, Channel1, Channel2, Channel3, Channel4, Channel5, Channel6, Channel7}

// Interrupt bits for TX channel n (IDF hal/esp32/include/hal/rmt_ll.h
// RMT_LL_EVENT_TX_DONE, _TX_ERROR and _TX_THRES).
func intDone(n uint8) uint32 { return 1 << (3 * n) }
func intErr(n uint8) uint32  { return 1 << (3*n + 2) }
func intThr(n uint8) uint32  { return 1 << (24 + n) }

func enableClock() {
	esp.DPORT.SetPERIP_CLK_EN_RMT_CLK_EN(1)
	esp.DPORT.SetPERIP_RST_EN_RMT_RST(1)
	esp.DPORT.SetPERIP_RST_EN_RMT_RST(0)
}

func enableInterrupt() {
	esp.DPORT.CORE_0_INTR_MAP[esp.IRQ_RMT].Set(cpuInterruptFromRMT)
	interrupt.New(cpuInterruptFromRMT, func(interrupt.Interrupt) {
		handleInterrupt()
	}).Enable()
}

// CLK_EN in channel 0 gates the register clock for the whole block
// (IDF rmt_ll_enable_periph_clock).
func initGroup() {
	esp.RMT.CHCONF[0].CONF0.SetBits(esp.RMT_CHCONF_CONF0_CLK_EN)
	esp.RMT.CHCONF[0].CONF0.ClearBits(esp.RMT_CHCONF_CONF0_MEM_PD)
	esp.RMT.APB_CONF.SetBits(esp.RMT_APB_CONF_APB_FIFO_MASK | esp.RMT_APB_CONF_MEM_TX_WRAP_EN)
}

// MEM_OWNER is left at 0 so software owns the block, as the legacy driver
// does for TX (IDF driver/deprecated/rmt_legacy.c rmt_internal_config).
func (c *Channel) setup(div uint32, idleLevel bool, carrier uint32) {
	regs := &esp.RMT.CHCONF[c.ch]
	conf0 := div<<esp.RMT_CHCONF_CONF0_DIV_CNT_Pos |
		1<<esp.RMT_CHCONF_CONF0_MEM_SIZE_Pos |
		regs.CONF0.Get()&esp.RMT_CHCONF_CONF0_CLK_EN
	conf1 := uint32(esp.RMT_CHCONF_CONF1_REF_ALWAYS_ON | esp.RMT_CHCONF_CONF1_IDLE_OUT_EN)
	if idleLevel {
		conf1 |= esp.RMT_CHCONF_CONF1_IDLE_OUT_LV
	}
	if carrier != 0 {
		esp.RMT.CHCARRIER_DUTY[c.ch].Set(carrier)
		conf0 |= esp.RMT_CHCONF_CONF0_CARRIER_OUT_LV
	}
	regs.CONF0.Set(conf0)
	regs.CONF1.Set(conf1)
	esp.RMT.CH_TX_LIM[c.ch].Set(memWords / 2)
}

func (c *Channel) resetMem() {
	conf1 := &esp.RMT.CHCONF[c.ch].CONF1
	conf1.SetBits(esp.RMT_CHCONF_CONF1_MEM_RD_RST | esp.RMT_CHCONF_CONF1_APB_MEM_RST)
	conf1.ClearBits(esp.RMT_CHCONF_CONF1_MEM_RD_RST | esp.RMT_CHCONF_CONF1_APB_MEM_RST)
}

func (c *Channel) start() {
	if c.carrier {
		esp.RMT.CHCONF[c.ch].CONF0.SetBits(esp.RMT_CHCONF_CONF0_CARRIER_EN)
	}
	esp.RMT.CHCONF[c.ch].CONF1.SetBits(esp.RMT_CHCONF_CONF1_TX_START)
}

// The ESP32 has no TX_STOP. End markers in the whole block make the
// transmitter stop at its next read (IDF rmt_tx.c rmt_tx_disable).
func (c *Channel) abort() {
	mem := c.mem()
	for i := range mem {
		mem[i].Set(0)
	}
}

func (c *Channel) carrierOff() {
	esp.RMT.CHCONF[c.ch].CONF0.ClearBits(esp.RMT_CHCONF_CONF0_CARRIER_EN)
}

func (c *Channel) readAddr() uint32 {
	return (esp.RMT.CHSTATUS[c.ch].Get() & esp.RMT_CHSTATUS_MEM_RADDR_EX_Msk) >> esp.RMT_CHSTATUS_MEM_RADDR_EX_Pos
}
