//go:build esp32c5

package machine

import (
	"device/esp"
	"runtime/interrupt"
)

// GPIO matrix signals (IDF soc/esp32c5/include/soc/gpio_sig_map.h).
const (
	i2sSignalTxBCK = 13
	i2sSignalTxWS  = 14
	i2sSignalTxSD  = 15
	i2sSignalRxSD  = 15
	i2sSignalRxBCK = 16
	i2sSignalRxWS  = 17
)

const cpuInterruptFromI2S = 15

const (
	gdmaOutEOF   = esp.AHB_DMA_OUT_INT_CH_RAW_OUT_EOF
	gdmaInSucEOF = esp.AHB_DMA_IN_INT_CH_RAW_IN_SUC_EOF
)

var i2sGDMARegs = i2sGDMA{
	outConf0:   &esp.DMA.CH[0].OUT_CONF0,
	outLink:    &esp.DMA.CH[0].OUT_LINK,
	outPeriSel: &esp.DMA.CH[0].OUT_PERI_SEL,
	outIntEna:  &esp.DMA.OUT_INT_CH[0].ENA,
	outIntClr:  &esp.DMA.OUT_INT_CH[0].CLR,
	outIntSt:   &esp.DMA.OUT_INT_CH[0].ST,
	outEOFAddr: &esp.DMA.CH[0].OUT_EOF_DES_ADDR,
	inConf0:    &esp.DMA.CH[0].IN_CONF0,
	inLink:     &esp.DMA.CH[0].IN_LINK,
	inPeriSel:  &esp.DMA.CH[0].IN_PERI_SEL,
	inIntEna:   &esp.DMA.IN_INT_CH[0].ENA,
	inIntClr:   &esp.DMA.IN_INT_CH[0].CLR,
	inIntSt:    &esp.DMA.IN_INT_CH[0].ST,
	inEOFAddr:  &esp.DMA.CH[0].IN_SUC_EOF_DES_ADDR,
}

func i2sEnableClocks() {
	esp.PCR.SetI2S_CONF_I2S_CLK_EN(1)
	esp.PCR.SetI2S_CONF_I2S_RST_EN(1)
	esp.PCR.SetI2S_CONF_I2S_RST_EN(0)
	if esp.PCR.GetGDMA_CONF_GDMA_CLK_EN() == 0 {
		esp.PCR.SetGDMA_CONF_GDMA_CLK_EN(1)
		esp.PCR.SetGDMA_CONF_GDMA_RST_EN(1)
		esp.PCR.SetGDMA_CONF_GDMA_RST_EN(0)
	}
	esp.DMA.MISC_CONF.SetBits(esp.AHB_DMA_MISC_CONF_CLK_EN)
}

// The C5 I2S clocks are in PCR (IDF hal/esp32c5/include/hal/i2s_ll.h).
func i2sSetTxClock(div, x, y, z, yn1 uint32) {
	i2sSetClockDiv(&esp.PCR.I2S_TX_CLKM_CONF, &esp.PCR.I2S_TX_CLKM_DIV_CONF,
		esp.PCR_I2S_TX_CLKM_CONF_I2S_TX_CLKM_DIV_NUM_Pos, div, x, y, z, yn1)
	esp.PCR.SetI2S_TX_CLKM_CONF_I2S_TX_CLKM_SEL(i2sPLL160MClockSel)
	esp.PCR.SetI2S_TX_CLKM_CONF_I2S_TX_CLKM_EN(1)
	esp.PCR.SetI2S_RX_CLKM_CONF_I2S_MCLK_SEL(0)
}

func i2sSetRxClock(div, x, y, z, yn1 uint32) {
	i2sSetClockDiv(&esp.PCR.I2S_RX_CLKM_CONF, &esp.PCR.I2S_RX_CLKM_DIV_CONF,
		esp.PCR_I2S_RX_CLKM_CONF_I2S_RX_CLKM_DIV_NUM_Pos, div, x, y, z, yn1)
	esp.PCR.SetI2S_RX_CLKM_CONF_I2S_RX_CLKM_SEL(i2sPLL160MClockSel)
	esp.PCR.SetI2S_RX_CLKM_CONF_I2S_RX_CLKM_EN(1)
}

func i2sEnableInterrupt() {
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_DMA_OUT_CH0].Set(cpuInterruptFromI2S + cpuInterruptMapOffset)
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_DMA_IN_CH0].Set(cpuInterruptFromI2S + cpuInterruptMapOffset)
	interrupt.New(cpuInterruptFromI2S, func(interrupt.Interrupt) {
		I2S0.handleInterrupt()
	}).Enable()
}

// MSB_SHIFT and BCK_DIV_NUM are in TX_CONF and RX_CONF on the C5,
// see IDF hal/esp32c5/include/hal/i2s_ll.h.
func (i2s *I2S) setMSBShift(v uint32) {
	i2s.Bus.SetTX_CONF_TX_MSB_SHIFT(v)
	i2s.Bus.SetRX_CONF_RX_MSB_SHIFT(v)
}

func (i2s *I2S) setBCKDiv(v uint32) {
	i2s.Bus.SetTX_CONF_TX_BCK_DIV_NUM(v)
	i2s.Bus.SetRX_CONF_RX_BCK_DIV_NUM(v)
}

// The AHB DMA takes the descriptor address in its own register,
// see IDF hal/esp32c5/include/hal/ahb_dma_ll.h.
func i2sStartOutLink(addr uint32) {
	esp.DMA.OUT_LINK_ADDR_CH0.Set(addr)
	i2sGDMARegs.outLink.Set(esp.AHB_DMA_CH_OUT_LINK_OUTLINK_START)
}

func i2sStartInLink(addr uint32) {
	esp.DMA.IN_LINK_ADDR_CH0.Set(addr)
	i2sGDMARegs.inLink.Set(esp.AHB_DMA_CH_IN_LINK_INLINK_START)
}

func i2sStopLinks() {
	i2sGDMARegs.outLink.Set(esp.AHB_DMA_CH_OUT_LINK_OUTLINK_STOP)
	i2sGDMARegs.inLink.Set(esp.AHB_DMA_CH_IN_LINK_INLINK_STOP)
}
