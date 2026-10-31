//go:build esp32s3 && usbotg

package machine

import (
	"device/esp"
	"machine/usb"
	"runtime/interrupt"
	"runtime/volatile"
	"sync/atomic"
	"unsafe"
)

// USB-OTG device driver for the ESP32-S3, enabled with -tags=usbotg. The DWC2
// core runs in slave (FIFO) mode, see the ESP32-S3 TRM USB On-The-Go chapter.

const NumberOfUSBEndpoints = 8

// Physical endpoints in use. TinyGo classes only use endpoints 0 to 3.
const otgNumEndpoints = 4

const cpuInterruptFromUSB = 8

// Espressif VID with the CDC PID of the 0x4000 | class scheme that
// Espressif's esp_tinyusb component uses.
const (
	usb_VID                 = uint16(0x303A)
	usb_PID                 = uint16(0x4001)
	usb_STRING_MANUFACTURER = "TinyGo"
	usb_STRING_PRODUCT      = "ESP32-S3 USB Device"
)

// GPIO matrix inputs of the OTG core and the constant levels. See esp-idf
// soc/esp32s3/include/soc/gpio_sig_map.h and soc/gpio_pins.h.
const (
	usbOTGIDDIGSignal     = 58
	usbOTGAVALIDSignal    = 59
	usbOTGBVALIDSignal    = 60
	usbOTGVBUSVALIDSignal = 61

	gpioMatrixConstHigh = 0x38
	gpioMatrixConstLow  = 0x3C
)

type otgInEndpoint struct {
	CTL    volatile.Register32
	_      uint32
	INT    volatile.Register32
	_      uint32
	TSIZ   volatile.Register32
	_      uint32
	TXFSTS volatile.Register32
	_      uint32
}

type otgOutEndpoint struct {
	CTL  volatile.Register32
	_    uint32
	INT  volatile.Register32
	_    uint32
	TSIZ volatile.Register32
	_    [3]uint32
}

func otgInEP(ep uint32) *otgInEndpoint {
	return (*otgInEndpoint)(unsafe.Add(unsafe.Pointer(&esp.USB_FS.IN_EP0.DIEPCTL), uintptr(ep)*0x20))
}

func otgOutEP(ep uint32) *otgOutEndpoint {
	return (*otgOutEndpoint)(unsafe.Add(unsafe.Pointer(&esp.USB_FS.OUT_EP0.DOEPCTL), uintptr(ep)*0x20))
}

// otgFIFO returns the data FIFO of an endpoint. Reads from any of them pop
// the shared RX FIFO.
func otgFIFO(ep uint32) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(esp.USB_FS), 0x1000+uintptr(ep)*0x1000))
}

// DCFG DEVSPD full speed with the 48 MHz PHY clock.
// The ESP32-S3 SVD has no DEVSPD field.
const dcfgDSPDFS48 = 3

// GRXSTSP packet status values.
const (
	rxPktstsOUTData   = 2
	rxPktstsSetupData = 6
)

// FIFO sizes in words. The S3 has 256 words of FIFO RAM, see esp-hal
// esp-metadata/devices/esp32s3/soc.toml usb_otg.fifo_depth_words.
const (
	rxFIFOWords  = 112
	tx0FIFOWords = 16
	tx1FIFOWords = 16
	tx2FIFOWords = 48
	tx3FIFOWords = 48
)

var (
	sendOnEP0DATADONE struct {
		offset int
		data   []byte
	}

	usbSetupBuf [8]byte
	usbRxBufLen [NumberOfUSBEndpoints]uint32
	usbRxReady  [NumberOfUSBEndpoints]bool
)

// usbRegLock serializes FIFO and endpoint register access between the USB
// interrupt and senders on the other core with scheduler=cores.
var usbRegLock atomic.Uint32

func lockUSBRegs() interrupt.State {
	for {
		state := interrupt.Disable()
		if usbRegLock.CompareAndSwap(0, 1) {
			return state
		}
		interrupt.Restore(state)
	}
}

func unlockUSBRegs(state interrupt.State) {
	usbRegLock.Store(0)
	interrupt.Restore(state)
}

// Configure starts the USB-OTG peripheral in device mode. The config is here
// for compatibility with the UART interface.
func (dev *USBDevice) Configure(config UARTConfig) {
	if dev.initcomplete {
		return
	}

	// Drop the D+ pull-up of USB Serial/JTAG so the host sees a disconnect,
	// USB 2.0 section 7.1.7.3. Otherwise it keeps talking to the ROM device.
	esp.USB_DEVICE.SetCONF0_DP_PULLUP(0)
	esp.USB_DEVICE.SetCONF0_PAD_PULL_OVERRIDE(1)
	usbDelayMs(100)

	esp.SYSTEM.SetPERIP_CLK_EN0_USB_CLK_EN(1)
	esp.SYSTEM.SetPERIP_RST_EN0_USB_RST(1)
	esp.SYSTEM.SetPERIP_RST_EN0_USB_RST(0)

	// Route the internal PHY to USB-OTG instead of USB Serial/JTAG, as esp-hal
	// does in esp-hal/src/usb/otg/mod.rs common_init.
	esp.RTC_CNTL.SetUSB_CONF_SW_HW_USB_PHY_SEL(1)
	esp.RTC_CNTL.SetUSB_CONF_SW_USB_PHY_SEL(1)
	esp.USB_WRAP.SetOTG_CONF_PHY_SEL(0)
	esp.USB_WRAP.SetOTG_CONF_USB_PAD_ENABLE(1)
	esp.USB_WRAP.SetOTG_CONF_PAD_PULL_OVERRIDE(0)
	esp.USB_WRAP.SetOTG_CONF_CLK_EN(1)
	esp.USB_WRAP.SetOTG_CONF_AHB_CLK_FORCE_ON(1)
	esp.USB_WRAP.SetOTG_CONF_PHY_CLK_FORCE_ON(1)

	// There is no VBUS or ID pin, so tie the session signals to device mode.
	setUSBOTGInput(usbOTGIDDIGSignal, gpioMatrixConstHigh)
	setUSBOTGInput(usbOTGBVALIDSignal, gpioMatrixConstHigh)
	setUSBOTGInput(usbOTGVBUSVALIDSignal, gpioMatrixConstHigh)
	setUSBOTGInput(usbOTGAVALIDSignal, gpioMatrixConstLow)

	// D- is GPIO19 and D+ is GPIO20.
	GPIO19.mux().ReplaceBits(3, 3, esp.IO_MUX_GPIO_FUN_DRV_Pos)
	GPIO20.mux().ReplaceBits(3, 3, esp.IO_MUX_GPIO_FUN_DRV_Pos)

	waitUSBBits(&esp.USB_FS.GRSTCTL, esp.USB_GRSTCTL_AHBIDLE, esp.USB_GRSTCTL_AHBIDLE)
	esp.USB_FS.GRSTCTL.SetBits(esp.USB_GRSTCTL_CSFTRST)
	waitUSBBits(&esp.USB_FS.GRSTCTL, esp.USB_GRSTCTL_CSFTRST, 0)
	waitUSBBits(&esp.USB_FS.GRSTCTL, esp.USB_GRSTCTL_AHBIDLE, esp.USB_GRSTCTL_AHBIDLE)

	// TRDT 5 matches esp-hal calculate_trdt_fn for the S3.
	gusbcfg := esp.USB_FS.GUSBCFG.Get()
	gusbcfg &^= esp.USB_GUSBCFG_FORCEHSTMODE | esp.USB_GUSBCFG_USBTRDTIM_Msk
	gusbcfg |= esp.USB_GUSBCFG_FORCEDEVMODE | esp.USB_GUSBCFG_PHYSEL | 5<<esp.USB_GUSBCFG_USBTRDTIM_Pos
	esp.USB_FS.GUSBCFG.Set(gusbcfg)
	waitUSBBits(&esp.USB_FS.GINTSTS, esp.USB_GINTSTS_CURMOD_INT, 0)

	esp.USB_FS.PCGCCTL.Set(0)
	dev.Detach()

	esp.USB_FS.GRXFSIZ.Set(rxFIFOWords)
	start := uint32(rxFIFOWords)
	esp.USB_FS.GNPTXFSIZ.Set(tx0FIFOWords<<esp.USB_GNPTXFSIZ_NPTXFDEP_Pos | start)
	start += tx0FIFOWords
	esp.USB_FS.DIEPTXF1.Set(tx1FIFOWords<<esp.USB_DIEPTXF_INEP1TXFDEP_Pos | start)
	start += tx1FIFOWords
	esp.USB_FS.DIEPTXF2.Set(tx2FIFOWords<<esp.USB_DIEPTXF_INEP1TXFDEP_Pos | start)
	start += tx2FIFOWords
	esp.USB_FS.DIEPTXF3.Set(tx3FIFOWords<<esp.USB_DIEPTXF_INEP1TXFDEP_Pos | start)
	flushRxFIFO()
	flushTxFIFO(0x10)

	esp.USB_FS.DCFG.Set(dcfgDSPDFS48)

	esp.USB_FS.GINTSTS.Set(0xFFFFFFFF)
	esp.USB_FS.GINTMSK.Set(esp.USB_GINTMSK_USBRSTMSK | esp.USB_GINTMSK_ENUMDONEMSK |
		esp.USB_GINTMSK_RXFLVIMSK | esp.USB_GINTMSK_IEPINTMSK | esp.USB_GINTMSK_OEPINTMSK |
		esp.USB_GINTMSK_USBSUSPMSK | esp.USB_GINTMSK_WKUPINTMSK)
	esp.USB_FS.DIEPMSK.Set(esp.USB_DIEPMSK_DI_XFERCOMPLMSK)
	esp.USB_FS.DOEPMSK.Set(esp.USB_DOEPMSK_XFERCOMPLMSK | esp.USB_DOEPMSK_SETUPMSK)
	esp.USB_FS.GAHBCFG.SetBits(esp.USB_GAHBCFG_GLBLLNTRMSK)

	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_USB].Set(cpuInterruptFromUSB)
	interrupt.New(cpuInterruptFromUSB, handleUSBIRQ).Enable()

	dev.Attach()
	dev.initcomplete = true
}

func setUSBOTGInput(signal, level uint32) {
	inFunc(signal).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | level<<esp.GPIO_FUNC_IN_SEL_CFG_IN_SEL_Pos)
}

// waitUSBBits waits until reg&mask equals value, with a limit so that a
// missing PHY clock does not hang the program.
func waitUSBBits(reg *volatile.Register32, mask, value uint32) bool {
	for i := 0; i < 1000000; i++ {
		if reg.Get()&mask == value {
			return true
		}
	}
	return false
}

// Attach connects the device to the USB bus by releasing soft disconnect.
func (dev *USBDevice) Attach() {
	esp.USB_FS.DCTL.ClearBits(esp.USB_DCTL_SFTDISCON)
}

// Detach disconnects the device from the USB bus with soft disconnect.
func (dev *USBDevice) Detach() {
	esp.USB_FS.DCTL.SetBits(esp.USB_DCTL_SFTDISCON)
}

func handleUSBIRQ(interrupt.Interrupt) {
	status := esp.USB_FS.GINTSTS.Get() & esp.USB_FS.GINTMSK.Get()

	if status&esp.USB_GINTSTS_USBSUSP != 0 {
		esp.USB_FS.GINTSTS.Set(esp.USB_GINTSTS_USBSUSP)
	}
	if status&esp.USB_GINTSTS_WKUPINT != 0 {
		esp.USB_FS.GINTSTS.Set(esp.USB_GINTSTS_WKUPINT)
		esp.USB_FS.PCGCCTL.ClearBits(esp.USB_PCGCCTL_STOPPCLK)
	}
	if status&esp.USB_GINTSTS_USBRST != 0 {
		esp.USB_FS.GINTSTS.Set(esp.USB_GINTSTS_USBRST)
		handleUSBReset()
	}
	if status&esp.USB_GINTSTS_ENUMDONE != 0 {
		esp.USB_FS.GINTSTS.Set(esp.USB_GINTSTS_ENUMDONE)
		// EP0 max packet size field 0 is 64 bytes.
		otgInEP(0).CTL.ClearBits(3)
		esp.USB_FS.DCTL.SetBits(esp.USB_DCTL_CGNPINNAK)
	}
	if status&esp.USB_GINTSTS_RXFLVI != 0 {
		handleRxFIFO()
	}
	if status&esp.USB_GINTSTS_OEPINT != 0 {
		handleOutEndpoints()
	}
	if status&esp.USB_GINTSTS_IEPINT != 0 {
		handleInEndpoints()
	}
}

func handleUSBReset() {
	state := lockUSBRegs()
	for ep := uint32(0); ep < otgNumEndpoints; ep++ {
		otgOutEP(ep).CTL.SetBits(esp.USB_OUT_EP_DOEPCTL_SNAK)
		in := otgInEP(ep)
		if in.CTL.HasBits(esp.USB_IN_EP_DIEPCTL_EPENA) {
			in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_SNAK | esp.USB_IN_EP_DIEPCTL_EPDIS)
		} else {
			in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_SNAK)
		}
		usbRxReady[ep] = false
	}
	unlockUSBRegs(state)
	esp.USB_FS.DCFG.ClearBits(esp.USB_DCFG_DEVADDR_Msk)
	flushRxFIFO()
	flushTxFIFO(0x10)

	esp.USB_FS.DAINT.Set(0xFFFFFFFF)
	esp.USB_FS.DAINTMSK.Set(1<<0 | 1<<16)
	sendOnEP0DATADONE.data = nil
	armEP0Out()

	usbConfiguration = 0
	USBDev.InitEndpointComplete = false
}

// handleRxFIFO drains the shared RX FIFO. The data of each OUT packet goes to
// the cache buffer of its endpoint.
func handleRxFIFO() {
	state := lockUSBRegs()
	for esp.USB_FS.GINTSTS.Get()&esp.USB_GINTSTS_RXFLVI != 0 {
		status := esp.USB_FS.GRXSTSP.Get()
		ep := status & 0xF
		bcnt := (status >> 4) & 0x7FF

		switch (status >> 17) & 0xF {
		case rxPktstsSetupData:
			w0 := otgFIFO(0).Get()
			w1 := otgFIFO(0).Get()
			for i := 0; i < 4; i++ {
				usbSetupBuf[i] = byte(w0 >> (8 * i))
				usbSetupBuf[i+4] = byte(w1 >> (8 * i))
			}
		case rxPktstsOUTData:
			readUSBFIFO(ep, bcnt)
		}
	}
	unlockUSBRegs(state)
}

func readUSBFIFO(ep, bcnt uint32) {
	words := (bcnt + 3) / 4
	if ep >= NumberOfUSBEndpoints || udd_ep_out_cache_buffer[ep] == nil || bcnt > uint32(len(udd_ep_out_cache_buffer[0])) {
		for i := uint32(0); i < words; i++ {
			otgFIFO(0).Get()
		}
		return
	}
	buf := udd_ep_out_cache_buffer[ep][:]
	for i := uint32(0); i < words; i++ {
		w := otgFIFO(0).Get()
		for j := uint32(0); j < 4 && i*4+j < bcnt; j++ {
			buf[i*4+j] = byte(w >> (8 * j))
		}
	}
	usbRxBufLen[ep] = bcnt
	usbRxReady[ep] = true
}

func handleOutEndpoints() {
	active := (esp.USB_FS.DAINT.Get() & esp.USB_FS.DAINTMSK.Get()) >> 16
	for ep := uint32(0); ep < otgNumEndpoints; ep++ {
		if active&(1<<ep) == 0 {
			continue
		}
		out := otgOutEP(ep)
		flags := out.INT.Get()
		out.INT.Set(flags)

		if ep == 0 {
			if flags&esp.USB_OUT_EP0_DOEPINT_SETUP != 0 {
				handleUSBSetup()
			} else if flags&esp.USB_OUT_EP0_DOEPINT_XFERCOMPL != 0 {
				usbRxReady[0] = false
				armEP0Out()
			}
			continue
		}
		if flags&esp.USB_OUT_EP_DOEPINT_XFERCOMPL != 0 {
			usbRxReady[ep] = false
			buf := udd_ep_out_cache_buffer[ep][:usbRxBufLen[ep]]
			if usbRxHandler[ep] == nil || usbRxHandler[ep](buf) {
				AckUsbOutTransfer(ep)
			}
		}
	}
}

func handleUSBSetup() {
	setup := usb.NewSetup(usbSetupBuf[:])
	sendOnEP0DATADONE.data = nil

	ok := false
	if setup.BmRequestType&usb.REQUEST_TYPE == usb.REQUEST_STANDARD {
		ok = handleStandardSetup(setup)
	} else if setup.WIndex < uint16(len(usbSetupHandler)) && usbSetupHandler[setup.WIndex] != nil {
		ok = usbSetupHandler[setup.WIndex](setup)
	}
	if !ok {
		// The core clears an EP0 stall on the next SETUP.
		otgInEP(0).CTL.SetBits(esp.USB_IN_EP0_DIEPCTL_STALL)
		otgOutEP(0).CTL.SetBits(esp.USB_OUT_EP0_DOEPCTL_STALL)
	}
	armEP0Out()
}

func handleInEndpoints() {
	active := esp.USB_FS.DAINT.Get() & esp.USB_FS.DAINTMSK.Get() & 0xFFFF
	for ep := uint32(0); ep < otgNumEndpoints; ep++ {
		if active&(1<<ep) == 0 {
			continue
		}
		in := otgInEP(ep)
		flags := in.INT.Get()
		in.INT.Set(flags)
		if flags&esp.USB_IN_EP_DIEPINT_XFERCOMPL == 0 {
			continue
		}

		if ep != 0 {
			if usbTxHandler[ep] != nil {
				usbTxHandler[ep]()
			}
			continue
		}
		if data := sendOnEP0DATADONE.data; data != nil {
			offset := sendOnEP0DATADONE.offset
			count := min(len(data)-offset, usb.EndpointPacketSize)
			sendOnEP0DATADONE.offset += count
			if sendOnEP0DATADONE.offset >= len(data) {
				sendOnEP0DATADONE.data = nil
			}
			sendViaEPIn(0, data[offset:offset+count])
		} else {
			armEP0Out()
		}
	}
}

func initEndpoint(ep, config uint32) {
	if ep == 0 || ep >= otgNumEndpoints {
		return
	}
	epType := config &^ usb.EndpointIn
	ctl := uint32(usb.EndpointPacketSize) | esp.USB_IN_EP_DIEPCTL_USBACTEP |
		esp.USB_IN_EP_DIEPCTL_SETD0PID | epType<<esp.USB_IN_EP_DIEPCTL_EPTYPE_Pos

	if config&usb.EndpointIn != 0 {
		state := lockUSBRegs()
		otgInEP(ep).CTL.Set(ctl | ep<<esp.USB_IN_EP_DIEPCTL_TXFNUM_Pos | esp.USB_IN_EP_DIEPCTL_SNAK)
		unlockUSBRegs(state)
		esp.USB_FS.DAINTMSK.SetBits(1 << ep)
		return
	}
	state := lockUSBRegs()
	otgOutEP(ep).CTL.Set(ctl)
	unlockUSBRegs(state)
	esp.USB_FS.DAINTMSK.SetBits(1 << (ep + 16))
	AckUsbOutTransfer(ep)
}

// SendUSBInPacket sends a packet for USB (interrupt in / bulk in).
func SendUSBInPacket(ep uint32, data []byte) bool {
	sendUSBPacket(ep, data)
	return true
}

//go:noinline
func sendUSBPacket(ep uint32, data []byte) {
	count := len(data)
	if ep == 0 {
		sendOnEP0DATADONE.data = nil
		if count > usb.EndpointPacketSize {
			count = usb.EndpointPacketSize
			sendOnEP0DATADONE.offset = count
			sendOnEP0DATADONE.data = data
		}
	}
	sendViaEPIn(ep, data[:count])
}

// sendViaEPIn starts a one packet IN transfer and pushes the data into the
// TX FIFO of the endpoint.
func sendViaEPIn(ep uint32, data []byte) {
	state := lockUSBRegs()
	in := otgInEP(ep)
	in.TSIZ.Set(1<<19 | uint32(len(data)))
	in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_EPENA | esp.USB_IN_EP_DIEPCTL_CNAK)

	fifo := otgFIFO(ep)
	for i := 0; i < len(data); i += 4 {
		var w uint32
		for j := 0; j < 4 && i+j < len(data); j++ {
			w |= uint32(data[i+j]) << (8 * j)
		}
		fifo.Set(w)
	}
	unlockUSBRegs(state)
}

// SendZlp sends a zero length packet on EP0 IN.
func SendZlp() {
	sendUSBPacket(0, nil)
}

// AckUsbOutTransfer re-arms an OUT endpoint for the next packet.
func AckUsbOutTransfer(ep uint32) {
	ep &= 0x7F
	state := lockUSBRegs()
	usbRxBufLen[ep] = 0
	out := otgOutEP(ep)
	out.TSIZ.Set(1<<19 | usb.EndpointPacketSize)
	out.CTL.SetBits(esp.USB_OUT_EP_DOEPCTL_EPENA | esp.USB_OUT_EP_DOEPCTL_CNAK)
	unlockUSBRegs(state)
}

// armEP0Out enables EP0 OUT for a data or status packet and up to 3
// back to back SETUP packets.
func armEP0Out() {
	state := lockUSBRegs()
	// DOEPTSIZ0 must not change while EP0 OUT is enabled, see USB_EP0_OutStart in the STM32 HAL.
	if !otgOutEP(0).CTL.HasBits(esp.USB_OUT_EP0_DOEPCTL_EPENA) {
		otgOutEP(0).TSIZ.Set(3<<29 | 1<<19 | usb.EndpointPacketSize)
		otgOutEP(0).CTL.SetBits(esp.USB_OUT_EP0_DOEPCTL_EPENA | esp.USB_OUT_EP0_DOEPCTL_CNAK)
	}
	unlockUSBRegs(state)
}

// handleUSBSetAddress stores the new address before the status ZLP goes out.
// The core still answers the status stage on address 0.
func handleUSBSetAddress(setup usb.Setup) bool {
	dcfg := esp.USB_FS.DCFG.Get() &^ esp.USB_DCFG_DEVADDR_Msk
	esp.USB_FS.DCFG.Set(dcfg | uint32(setup.WValueL&0x7F)<<esp.USB_DCFG_DEVADDR_Pos)
	SendZlp()
	return true
}

// ReceiveUSBControlPacket receives the data stage of a control OUT request.
// It runs inside the SETUP handler, so it drains the RX FIFO itself.
func ReceiveUSBControlPacket() ([cdcLineInfoSize]byte, error) {
	var b [cdcLineInfoSize]byte
	usbRxReady[0] = false
	armEP0Out()

	for i := 0; i < 2000000; i++ {
		if esp.USB_FS.GINTSTS.Get()&esp.USB_GINTSTS_RXFLVI != 0 {
			handleRxFIFO()
		}
		if usbRxReady[0] {
			usbRxReady[0] = false
			copy(b[:], udd_ep_out_cache_buffer[0][:usbRxBufLen[0]])
			return b, nil
		}
	}
	return b, ErrUSBReadTimeout
}

// SetStallEPIn stalls an IN endpoint.
func (dev *USBDevice) SetStallEPIn(ep uint32) {
	ep &= 0x7F
	state := lockUSBRegs()
	in := otgInEP(ep)
	if ep == 0 || in.CTL.Get()&esp.USB_IN_EP_DIEPCTL_EPENA == 0 {
		in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_SNAK | esp.USB_IN_EP_DIEPCTL_STALL)
	} else {
		in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_SNAK)
		waitUSBBits(&in.INT, esp.USB_IN_EP_DIEPINT_INEPNAKEFF, esp.USB_IN_EP_DIEPINT_INEPNAKEFF)
		in.CTL.SetBits(esp.USB_IN_EP_DIEPCTL_EPDIS | esp.USB_IN_EP_DIEPCTL_STALL)
		waitUSBBits(&in.INT, esp.USB_IN_EP_DIEPINT_EPDISBLD, esp.USB_IN_EP_DIEPINT_EPDISBLD)
		in.INT.Set(esp.USB_IN_EP_DIEPINT_EPDISBLD | esp.USB_IN_EP_DIEPINT_INEPNAKEFF)
	}
	flushTxFIFO(ep)
	unlockUSBRegs(state)
}

// SetStallEPOut stalls an OUT endpoint.
func (dev *USBDevice) SetStallEPOut(ep uint32) {
	ep &= 0x7F
	state := lockUSBRegs()
	out := otgOutEP(ep)
	if ep == 0 || out.CTL.Get()&esp.USB_OUT_EP_DOEPCTL_EPENA == 0 {
		out.CTL.SetBits(esp.USB_OUT_EP_DOEPCTL_STALL)
		unlockUSBRegs(state)
		return
	}
	// Disabling an enabled OUT endpoint needs a global OUT NAK, as in
	// TinyUSB src/portable/synopsys/dwc2/dcd_dwc2.c edpt_disable.
	esp.USB_FS.DCTL.SetBits(esp.USB_DCTL_SGOUTNAK)
	waitUSBBits(&esp.USB_FS.GINTSTS, esp.USB_GINTSTS_GOUTNAKEFF, esp.USB_GINTSTS_GOUTNAKEFF)
	out.CTL.SetBits(esp.USB_OUT_EP_DOEPCTL_EPDIS | esp.USB_OUT_EP_DOEPCTL_STALL)
	waitUSBBits(&out.INT, esp.USB_OUT_EP_DOEPINT_EPDISBLD, esp.USB_OUT_EP_DOEPINT_EPDISBLD)
	out.INT.Set(esp.USB_OUT_EP_DOEPINT_EPDISBLD)
	esp.USB_FS.DCTL.SetBits(esp.USB_DCTL_CGOUTNAK)
	unlockUSBRegs(state)
}

// ClearStallEPIn clears the stall on an IN endpoint and resets it to DATA0.
func (dev *USBDevice) ClearStallEPIn(ep uint32) {
	ep &= 0x7F
	state := lockUSBRegs()
	ctl := &otgInEP(ep).CTL
	ctl.ClearBits(esp.USB_IN_EP_DIEPCTL_STALL)
	ctl.SetBits(esp.USB_IN_EP_DIEPCTL_SETD0PID)
	unlockUSBRegs(state)
}

// ClearStallEPOut clears the stall on an OUT endpoint, resets it to DATA0
// and re-arms it.
func (dev *USBDevice) ClearStallEPOut(ep uint32) {
	ep &= 0x7F
	state := lockUSBRegs()
	ctl := &otgOutEP(ep).CTL
	ctl.ClearBits(esp.USB_OUT_EP_DOEPCTL_STALL)
	ctl.SetBits(esp.USB_OUT_EP_DOEPCTL_SETD0PID)
	unlockUSBRegs(state)
	AckUsbOutTransfer(ep)
}

func flushTxFIFO(txfnum uint32) {
	esp.USB_FS.GRSTCTL.Set(esp.USB_GRSTCTL_TXFFLSH | txfnum<<esp.USB_GRSTCTL_TXFNUM_Pos)
	waitUSBBits(&esp.USB_FS.GRSTCTL, esp.USB_GRSTCTL_TXFFLSH, 0)
}

func flushRxFIFO() {
	esp.USB_FS.GRSTCTL.Set(esp.USB_GRSTCTL_RXFFLSH)
	waitUSBBits(&esp.USB_FS.GRSTCTL, esp.USB_GRSTCTL_RXFFLSH, 0)
}

// FlushSerial is a no-op, the CDC class sends from its own ring buffer.
func FlushSerial() {}

// EnterBootloader restarts into the ROM download mode on USB Serial/JTAG.
func EnterBootloader() {
	interrupt.Disable()

	// Drop off the bus first so the host enumerates USB Serial/JTAG anew.
	esp.USB_FS.DCTL.SetBits(esp.USB_DCTL_SFTDISCON)
	usbDelayMs(500)
	usbPHYToSerialJTAG()

	// Reset both cores, as esp_restart does. A core reset keeps the RTC
	// registers, so the ROM sees FORCE_DOWNLOAD_BOOT and the PHY routing.
	esp.RTC_CNTL.SetOPTION1_FORCE_DOWNLOAD_BOOT(1)
	esp.RTC_CNTL.OPTIONS0.SetBits(esp.RTC_CNTL_OPTIONS0_SW_APPCPU_RST | esp.RTC_CNTL_OPTIONS0_SW_PROCPU_RST)
	for {
	}
}

// usbDelayMs spins without timers or interrupts. One RTC register read takes
// about 365 ns, measured on a XIAO ESP32-S3 at 240 MHz.
func usbDelayMs(ms int) {
	for i := 0; i < ms*2740; i++ {
		_ = esp.RTC_CNTL.OPTIONS0.Get()
	}
}

// usbPHYToSerialJTAG gives the internal PHY back to USB Serial/JTAG, as
// usb_phy_ll_int_jtag_enable in esp-idf hal/esp32s3/include/hal/usb_phy_ll.h.
func usbPHYToSerialJTAG() {
	esp.USB_WRAP.SetOTG_CONF_USB_PAD_ENABLE(0)
	esp.SYSTEM.SetPERIP_RST_EN0_USB_RST(1)
	esp.SYSTEM.SetPERIP_CLK_EN0_USB_CLK_EN(0)

	esp.SYSTEM.SetPERIP_CLK_EN1_USB_DEVICE_CLK_EN(1)
	esp.SYSTEM.SetPERIP_RST_EN1_USB_DEVICE_RST(0)
	esp.USB_DEVICE.SetCONF0_PHY_SEL(0)
	esp.USB_DEVICE.SetCONF0_PAD_PULL_OVERRIDE(0)
	esp.USB_DEVICE.SetCONF0_DP_PULLUP(1)
	esp.USB_DEVICE.SetCONF0_USB_PAD_ENABLE(1)
	esp.RTC_CNTL.SetUSB_CONF_SW_HW_USB_PHY_SEL(1)
	esp.RTC_CNTL.SetUSB_CONF_SW_USB_PHY_SEL(0)
}
