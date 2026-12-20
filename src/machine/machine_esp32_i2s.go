//go:build esp32

package machine

import (
	"device/esp"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// GPIO matrix signals for I2S0. Serial data uses the top bit of the parallel
// bus (IDF soc/esp32/i2s_periph.c and soc/esp32/include/soc/gpio_sig_map.h).
const (
	i2sSignalTxBCK = 23
	i2sSignalTxWS  = 25
	i2sSignalTxSD  = 163
	i2sSignalRxSD  = 155
	i2sSignalRxBCK = 27
	i2sSignalRxWS  = 28
)

// Line 18 is the last free level 1 peripheral line, see the UART lines in
// machine_esp32.go.
const cpuInterruptFromI2S = 18

// a in MCLK = 160 MHz / (N + b/a) has 6 bits
// (IDF hal/esp32/include/hal/i2s_ll.h, I2S_LL_CLK_FRAC_DIV_AB_MAX).
const i2sMCLKDividerMax = 63

const (
	i2sOutEOF   = esp.I2S_INT_ST_OUT_EOF
	i2sInSucEOF = esp.I2S_INT_ST_IN_SUC_EOF

	i2sLinkAddrMask = 0xfffff
)

// i2sDMA holds the DMA interrupt registers. The ESP32 I2S has its own DMA,
// so TX and RX share one set of registers.
type i2sDMA struct {
	outIntEna, outIntClr, outIntSt, outEOFAddr *volatile.Register32
	inIntEna, inIntClr, inIntSt, inEOFAddr     *volatile.Register32
}

var i2sDMARegs = i2sDMA{
	outIntEna:  &esp.I2S0.INT_ENA,
	outIntClr:  &esp.I2S0.INT_CLR,
	outIntSt:   &esp.I2S0.INT_ST,
	outEOFAddr: &esp.I2S0.OUT_EOF_DES_ADDR,
	inIntEna:   &esp.I2S0.INT_ENA,
	inIntClr:   &esp.I2S0.INT_CLR,
	inIntSt:    &esp.I2S0.INT_ST,
	inEOFAddr:  &esp.I2S0.IN_EOF_DES_ADDR,
}

// i2sEnableClocks follows i2s_ll_enable_bus_clock, i2s_ll_reset_register and
// i2s_ll_enable_core_clock in IDF hal/esp32/include/hal/i2s_ll.h.
func i2sEnableClocks() {
	esp.DPORT.SetPERIP_CLK_EN_I2S0_CLK_EN(1)
	esp.DPORT.SetPERIP_RST_EN_I2S0_RST(1)
	esp.DPORT.SetPERIP_RST_EN_I2S0_RST(0)
	esp.I2S0.SetCLKM_CONF_CLK_EN(1)
	esp.I2S0.CONF2.Set(0)
}

func i2sEnableInterrupt() {
	esp.DPORT.CORE_0_INTR_MAP[esp.IRQ_I2S0].Set(cpuInterruptFromI2S)
	interrupt.New(cpuInterruptFromI2S, func(interrupt.Interrupt) {
		I2S0.handleInterrupt()
	}).Enable()
}

// configureBus follows i2s_hal_std_set_tx_slot and i2s_hal_std_set_rx_slot
// for SOC_I2S_HW_VERSION_1 in IDF hal/i2s_hal.c.
func (i2s *I2S) configureBus(slave bool) {
	config := i2s.config
	conf := uint32(0)
	fifoMod := uint32(2)
	if config.DataFormat == I2SDataFormat16bit {
		// Right channel in the upper half, as I2S_STD_*_SLOT_DEFAULT_CONFIG
		// sets msb_right for 16-bit (IDF esp_driver_i2s/include/driver/i2s_std.h).
		conf |= esp.I2S_CONF_TX_MSB_RIGHT | esp.I2S_CONF_RX_MSB_RIGHT
		fifoMod = 0
	}
	if slave {
		conf |= esp.I2S_CONF_TX_SLAVE_MOD | esp.I2S_CONF_RX_SLAVE_MOD
	}
	if config.Mode == I2SModeSourceReceiver {
		conf |= esp.I2S_CONF_SIG_LOOPBACK | esp.I2S_CONF_RX_SLAVE_MOD
	}
	if config.Standard == I2StandardPhilips {
		conf |= esp.I2S_CONF_TX_MSB_SHIFT | esp.I2S_CONF_RX_MSB_SHIFT
	}

	i2s.Bus.CONF.Set(conf)
	i2s.Bus.CONF1.SetBits(esp.I2S_CONF1_TX_PCM_BYPASS | esp.I2S_CONF1_RX_PCM_BYPASS)
	i2s.Bus.CONF_CHAN.Set(0)
	i2s.Bus.FIFO_CONF.Set(32<<esp.I2S_FIFO_CONF_RX_DATA_NUM_Pos | 32<<esp.I2S_FIFO_CONF_TX_DATA_NUM_Pos |
		esp.I2S_FIFO_CONF_DSCR_EN | fifoMod<<esp.I2S_FIFO_CONF_TX_FIFO_MOD_Pos | fifoMod<<esp.I2S_FIFO_CONF_RX_FIFO_MOD_Pos |
		esp.I2S_FIFO_CONF_TX_FIFO_MOD_FORCE_EN | esp.I2S_FIFO_CONF_RX_FIFO_MOD_FORCE_EN)
	i2s.Bus.SetSAMPLE_RATE_CONF_TX_BITS_MOD(uint32(config.DataFormat))
	i2s.Bus.SetSAMPLE_RATE_CONF_RX_BITS_MOD(uint32(config.DataFormat))
}

// setClockDiv sets MCLK = PLL_D2 / (div + numer/denom). TX and RX share it
// (IDF hal/esp32/include/hal/i2s_ll.h, i2s_ll_set_raw_mclk_div).
func (i2s *I2S) setClockDiv(div, denom, numer, bck uint32) {
	i2s.Bus.CLKM_CONF.Set(esp.I2S_CLKM_CONF_CLK_EN | div<<esp.I2S_CLKM_CONF_CLKM_DIV_NUM_Pos |
		numer<<esp.I2S_CLKM_CONF_CLKM_DIV_B_Pos | denom<<esp.I2S_CLKM_CONF_CLKM_DIV_A_Pos)
	i2s.Bus.SetSAMPLE_RATE_CONF_TX_BCK_DIV_NUM(bck)
	i2s.Bus.SetSAMPLE_RATE_CONF_RX_BCK_DIV_NUM(bck)
}

// startRx and startTx follow IDF esp_driver_i2s/i2s_common.c, plus an AHB
// FIFO reset so no stale frame is sent after Enable(true).
func (i2s *I2S) startRx() {
	i2s.Bus.CONF.SetBits(esp.I2S_CONF_RX_RESET | esp.I2S_CONF_RX_FIFO_RESET)
	i2s.Bus.CONF.ClearBits(esp.I2S_CONF_RX_RESET | esp.I2S_CONF_RX_FIFO_RESET)
	i2s.Bus.LC_CONF.SetBits(esp.I2S_LC_CONF_IN_RST | esp.I2S_LC_CONF_AHBM_FIFO_RST)
	i2s.Bus.LC_CONF.ClearBits(esp.I2S_LC_CONF_IN_RST | esp.I2S_LC_CONF_AHBM_FIFO_RST)
	// RXEOF_NUM counts words on the ESP32 (IDF i2s_ll_rx_set_eof_num).
	i2s.Bus.RXEOF_NUM.Set(i2sBufferWords)
	i2s.Bus.INT_CLR.Set(i2sInSucEOF)
	i2s.Bus.INT_ENA.SetBits(i2sInSucEOF)
	i2s.Bus.IN_LINK.Set(uint32(uintptr(unsafe.Pointer(&i2s.rxDesc[0])))&i2sLinkAddrMask | esp.I2S_IN_LINK_INLINK_START)
	i2s.Bus.CONF.SetBits(esp.I2S_CONF_RX_START)
}

func (i2s *I2S) startTx() {
	i2s.Bus.CONF.SetBits(esp.I2S_CONF_TX_RESET | esp.I2S_CONF_TX_FIFO_RESET)
	i2s.Bus.CONF.ClearBits(esp.I2S_CONF_TX_RESET | esp.I2S_CONF_TX_FIFO_RESET)
	i2s.Bus.LC_CONF.SetBits(esp.I2S_LC_CONF_OUT_RST | esp.I2S_LC_CONF_AHBM_FIFO_RST)
	i2s.Bus.LC_CONF.ClearBits(esp.I2S_LC_CONF_OUT_RST | esp.I2S_LC_CONF_AHBM_FIFO_RST)
	i2s.Bus.INT_CLR.Set(i2sOutEOF)
	i2s.Bus.INT_ENA.SetBits(i2sOutEOF)
	i2s.Bus.OUT_LINK.Set(uint32(uintptr(unsafe.Pointer(&i2s.txDesc[0])))&i2sLinkAddrMask | esp.I2S_OUT_LINK_OUTLINK_START)
	i2s.Bus.CONF.SetBits(esp.I2S_CONF_TX_START)
}

func (i2s *I2S) stopBus() {
	i2s.Bus.CONF.ClearBits(esp.I2S_CONF_TX_START | esp.I2S_CONF_RX_START)
	i2s.Bus.OUT_LINK.Set(esp.I2S_OUT_LINK_OUTLINK_STOP)
	i2s.Bus.IN_LINK.Set(esp.I2S_IN_LINK_INLINK_STOP)
}
