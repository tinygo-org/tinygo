//go:build esp32c3 || esp32c5 || esp32c6 || esp32s3

package rmt

import "device/esp"

// 48 words per channel block (IDF soc/<chip>/include/soc/soc_caps.h
// SOC_RMT_MEM_WORDS_PER_CHANNEL).
const memWords = 48

// Interrupt bits for TX channel n (IDF hal/<chip>/include/hal/rmt_ll.h
// RMT_LL_EVENT_TX_DONE, _TX_ERROR and _TX_THRES).
func intDone(n uint8) uint32 { return 1 << n }
func intErr(n uint8) uint32  { return 1 << (4 + n) }
func intThr(n uint8) uint32  { return 1 << (8 + n) }

func initGroup() {
	esp.RMT.SYS_CONF.ClearBits(esp.RMT_SYS_CONF_MEM_FORCE_PD | esp.RMT_SYS_CONF_MEM_FORCE_PU)
	esp.RMT.SYS_CONF.SetBits(esp.RMT_SYS_CONF_CLK_EN | esp.RMT_SYS_CONF_MEM_CLK_FORCE_ON |
		esp.RMT_SYS_CONF_APB_FIFO_MASK)
}

func (c *Channel) setup(div uint32, idleLevel bool, carrier uint32) {
	conf0 := &esp.RMT.CH_TX_CONF0[c.ch]
	conf := div<<esp.RMT_CH_TX_CONF0_DIV_CNT_Pos |
		1<<esp.RMT_CH_TX_CONF0_MEM_SIZE_Pos |
		esp.RMT_CH_TX_CONF0_MEM_TX_WRAP_EN |
		esp.RMT_CH_TX_CONF0_IDLE_OUT_EN
	if idleLevel {
		conf |= esp.RMT_CH_TX_CONF0_IDLE_OUT_LV
	}
	if carrier != 0 {
		esp.RMT.CHCARRIER_DUTY[c.ch].Set(carrier)
		conf |= esp.RMT_CH_TX_CONF0_CARRIER_EFF_EN |
			esp.RMT_CH_TX_CONF0_CARRIER_OUT_LV
	}
	conf0.Set(conf)
	esp.RMT.CH_TX_LIM[c.ch].Set(memWords / 2)
	conf0.SetBits(esp.RMT_CH_TX_CONF0_CONF_UPDATE)
}

func (c *Channel) resetMem() {
	conf0 := &esp.RMT.CH_TX_CONF0[c.ch]
	conf0.SetBits(esp.RMT_CH_TX_CONF0_MEM_RD_RST | esp.RMT_CH_TX_CONF0_APB_MEM_RST)
	conf0.ClearBits(esp.RMT_CH_TX_CONF0_MEM_RD_RST | esp.RMT_CH_TX_CONF0_APB_MEM_RST)
}

// CARRIER_EN stays off while idle so the carrier restarts in phase with
// the data. Set it in the same write as TX_START (measured on C3, C5, C6, S3).
func (c *Channel) start() {
	start := uint32(esp.RMT_CH_TX_CONF0_CONF_UPDATE | esp.RMT_CH_TX_CONF0_TX_START)
	if c.carrier {
		start |= esp.RMT_CH_TX_CONF0_CARRIER_EN
	}
	esp.RMT.CH_TX_CONF0[c.ch].SetBits(start)
}

func (c *Channel) abort() {
	esp.RMT.CH_TX_CONF0[c.ch].SetBits(esp.RMT_CH_TX_CONF0_TX_STOP | esp.RMT_CH_TX_CONF0_CONF_UPDATE)
}

func (c *Channel) carrierOff() {
	conf0 := &esp.RMT.CH_TX_CONF0[c.ch]
	conf0.ClearBits(esp.RMT_CH_TX_CONF0_CARRIER_EN)
	conf0.SetBits(esp.RMT_CH_TX_CONF0_CONF_UPDATE)
}

func (c *Channel) readAddr() uint32 {
	return esp.RMT.CH_TX_STATUS[c.ch].Get() & esp.RMT_CH_TX_STATUS_MEM_RADDR_EX_Msk
}
