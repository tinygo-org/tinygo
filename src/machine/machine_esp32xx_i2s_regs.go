//go:build esp32c3 || esp32c6 || esp32s3

package machine

// GDMA link bits on C3, C6 and S3 (IDF soc/*/include/soc/gdma_struct.h).
const (
	gdmaLinkAddrMask = 0xfffff
	gdmaOutLinkStop  = 1 << 20
	gdmaOutLinkStart = 1 << 21
	gdmaInLinkStop   = 1 << 21
	gdmaInLinkStart  = 1 << 22
)

func i2sStartOutLink(addr uint32) {
	i2sGDMARegs.outLink.Set(addr&gdmaLinkAddrMask | gdmaOutLinkStart)
}

func i2sStartInLink(addr uint32) {
	i2sGDMARegs.inLink.Set(addr&gdmaLinkAddrMask | gdmaInLinkStart)
}

func i2sStopLinks() {
	i2sGDMARegs.outLink.Set(gdmaOutLinkStop)
	i2sGDMARegs.inLink.Set(gdmaInLinkStop)
}

func (i2s *I2S) setMSBShift(v uint32) {
	i2s.Bus.SetTX_CONF1_TX_MSB_SHIFT(v)
	i2s.Bus.SetRX_CONF1_RX_MSB_SHIFT(v)
}

func (i2s *I2S) setBCKDiv(v uint32) {
	i2s.Bus.SetTX_CONF1_TX_BCK_DIV_NUM(v)
	i2s.Bus.SetRX_CONF1_RX_BCK_DIV_NUM(v)
}
