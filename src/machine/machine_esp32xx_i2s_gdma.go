//go:build esp32c3 || esp32c5 || esp32c6 || esp32s3

package machine

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// GDMA channel bits, the same on C3, C6 and S3 (IDF soc/*/include/soc/gdma_struct.h).
const (
	gdmaConf0Rst      = 1 << 0
	gdmaInConf0Burst  = 1<<2 | 1<<3
	gdmaOutConf0Burst = 1<<4 | 1<<5
	gdmaPeriSelI2S0   = 3
)

// I2S clock values from IDF hal/esp32c3/include/hal/i2s_ll.h.
const (
	i2sPLL160MClockSel   = 2
	i2sMCLKDividerMax    = 511
	i2sUpdateTimeoutLoop = 100000
)

// i2sDMA holds the GDMA channel 0 registers. The layout differs per chip.
type i2sDMA struct {
	outConf0, outLink, outPeriSel, outIntEna, outIntClr, outIntSt, outEOFAddr *volatile.Register32
	inConf0, inLink, inPeriSel, inIntEna, inIntClr, inIntSt, inEOFAddr        *volatile.Register32
}

func (i2s *I2S) configureBus(slave bool) {
	config := i2s.config
	bits := uint32(config.DataFormat) - 1
	txConf := uint32(esp.I2S_TX_CONF_TX_TDM_EN | esp.I2S_TX_CONF_TX_PCM_BYPASS | esp.I2S_TX_CONF_TX_STOP_EN |
		esp.I2S_TX_CONF_TX_LEFT_ALIGN | esp.I2S_TX_CONF_TX_MONO_FST_VLD)
	rxConf := uint32(esp.I2S_RX_CONF_RX_TDM_EN | esp.I2S_RX_CONF_RX_PCM_BYPASS | esp.I2S_RX_CONF_RX_LEFT_ALIGN |
		esp.I2S_RX_CONF_RX_MONO_FST_VLD | 2<<esp.I2S_RX_CONF_RX_STOP_MODE_Pos)
	if slave {
		txConf |= esp.I2S_TX_CONF_TX_SLAVE_MOD
		rxConf |= esp.I2S_RX_CONF_RX_SLAVE_MOD
	}
	if config.Mode == I2SModeSourceReceiver {
		// RX uses the TX BCK and WS (esp-hal src/i2s/master.rs, Config::Tdm).
		txConf |= esp.I2S_TX_CONF_SIG_LOOPBACK
		rxConf |= esp.I2S_RX_CONF_RX_SLAVE_MOD
	}
	msbShift := uint32(0)
	if config.Standard == I2StandardPhilips {
		msbShift = 1
	}

	i2s.Bus.TX_CONF.Set(txConf)
	i2s.Bus.SetTX_CONF1_TX_TDM_WS_WIDTH(bits)
	i2s.Bus.SetTX_CONF1_TX_BITS_MOD(bits)
	i2s.Bus.SetTX_CONF1_TX_HALF_SAMPLE_BITS(bits)
	i2s.Bus.SetTX_CONF1_TX_TDM_CHAN_BITS(bits)
	i2s.Bus.TX_TDM_CTRL.Set(1<<esp.I2S_TX_TDM_CTRL_TX_TDM_TOT_CHAN_NUM_Pos | 3)

	i2s.Bus.RX_CONF.Set(rxConf)
	i2s.Bus.SetRX_CONF1_RX_TDM_WS_WIDTH(bits)
	i2s.Bus.SetRX_CONF1_RX_BITS_MOD(bits)
	i2s.Bus.SetRX_CONF1_RX_HALF_SAMPLE_BITS(bits)
	i2s.Bus.SetRX_CONF1_RX_TDM_CHAN_BITS(bits)
	i2s.setMSBShift(msbShift)
	i2s.Bus.RX_TDM_CTRL.Set(1<<esp.I2S_RX_TDM_CTRL_RX_TDM_TOT_CHAN_NUM_Pos | 3)
}

// setClockDiv writes MCLK = 160 MHz / (div + numer/denom) the same way as
// i2s_ll_tx_set_mclk in IDF hal/esp32c3/include/hal/i2s_ll.h.
func (i2s *I2S) setClockDiv(div, denom, numer, bck uint32) {
	var x, y, z, yn1 uint32
	if denom != 0 && numer != 0 {
		if numer*2 > denom {
			yn1 = 1
			z = denom - numer
		} else {
			z = numer
		}
		x = denom/z - 1
		y = denom % z
	}
	i2sSetTxClock(div, x, y, z, yn1)
	i2sSetRxClock(div, x, y, z, yn1)
	i2s.setBCKDiv(bck - 1)
}

func (i2s *I2S) startRx() {
	g := &i2sDMARegs
	i2s.Bus.RX_CONF.SetBits(esp.I2S_RX_CONF_RX_RESET | esp.I2S_RX_CONF_RX_FIFO_RESET)
	i2s.Bus.RX_CONF.ClearBits(esp.I2S_RX_CONF_RX_RESET | esp.I2S_RX_CONF_RX_FIFO_RESET)
	i2s.Bus.RXEOF_NUM.Set(i2sBufferBytes)
	g.inConf0.Set(gdmaConf0Rst)
	g.inConf0.Set(gdmaInConf0Burst)
	g.inPeriSel.Set(gdmaPeriSelI2S0)
	i2sStartInLink(uint32(uintptr(unsafe.Pointer(&i2s.rxDesc[0]))))
	g.inIntClr.Set(i2sInSucEOF)
	g.inIntEna.SetBits(i2sInSucEOF)
	i2s.update(&i2s.Bus.RX_CONF, esp.I2S_RX_CONF_RX_UPDATE)
	i2s.Bus.RX_CONF.SetBits(esp.I2S_RX_CONF_RX_START)
}

func (i2s *I2S) startTx() {
	g := &i2sDMARegs
	i2s.Bus.TX_CONF.SetBits(esp.I2S_TX_CONF_TX_RESET | esp.I2S_TX_CONF_TX_FIFO_RESET)
	i2s.Bus.TX_CONF.ClearBits(esp.I2S_TX_CONF_TX_RESET | esp.I2S_TX_CONF_TX_FIFO_RESET)
	g.outConf0.Set(gdmaConf0Rst)
	g.outConf0.Set(gdmaOutConf0Burst)
	g.outPeriSel.Set(gdmaPeriSelI2S0)
	i2sStartOutLink(uint32(uintptr(unsafe.Pointer(&i2s.txDesc[0]))))
	g.outIntClr.Set(i2sOutEOF)
	g.outIntEna.SetBits(i2sOutEOF)
	i2s.update(&i2s.Bus.TX_CONF, esp.I2S_TX_CONF_TX_UPDATE)
	i2s.Bus.TX_CONF.SetBits(esp.I2S_TX_CONF_TX_START)
}

// update syncs the register values into the I2S clock domain.
func (i2s *I2S) update(reg *volatile.Register32, bit uint32) {
	reg.SetBits(bit)
	for i := 0; i < i2sUpdateTimeoutLoop && reg.HasBits(bit); i++ {
	}
}

func (i2s *I2S) stopBus() {
	g := &i2sDMARegs
	i2s.Bus.TX_CONF.ClearBits(esp.I2S_TX_CONF_TX_START)
	i2s.Bus.RX_CONF.ClearBits(esp.I2S_RX_CONF_RX_START)
	i2sStopLinks()
	// Reset the channels before Configure resets I2S, or GDMA on the C3 and C6
	// can stall after a change of bit width.
	g.outConf0.Set(gdmaConf0Rst)
	g.outConf0.Set(0)
	g.inConf0.Set(gdmaConf0Rst)
	g.inConf0.Set(0)
}

// i2sSetClockDiv writes a fixed divider first and then the real one, as
// i2s_ll_tx_set_mclk does (IDF hal/esp32c3/include/hal/i2s_ll.h).
func i2sSetClockDiv(conf, divConf *volatile.Register32, divNumPos, div, x, y, z, yn1 uint32) {
	conf.ReplaceBits(7, 0xff, uint8(divNumPos))
	divConf.Set(i2sClockDivConf(317, 7, 3, 0))
	conf.ReplaceBits(div, 0xff, uint8(divNumPos))
	divConf.Set(i2sClockDivConf(x, y, z, yn1))
}

func i2sClockDivConf(x, y, z, yn1 uint32) uint32 {
	return x<<18 | y<<9 | z | yn1<<27
}
