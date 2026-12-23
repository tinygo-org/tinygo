//go:build py32f403xx && py32f403_usb

package machine

import (
	"device/py32"
	"machine/usb"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

const NumberOfUSBEndpoints = 8

// Applications supply their USB identity through machine/usb.
const (
	usb_VID                 = uint16(0)
	usb_PID                 = uint16(0)
	usb_STRING_MANUFACTURER = "TinyGo"
	usb_STRING_PRODUCT      = "PY32F403 USB device"
)

// PY32F403 RM section 23.3.4 requires byte reads, including read-to-clear interrupts.
// Do not use generated USB_Type read-modify-write helpers.
type py32USBRegisters struct {
	address     volatile.Register8 // 0x00: ADD; UPDATE is read-only
	power       volatile.Register8 // 0x01: suspend/resume/reset
	_           [2]uint8
	intrUSB     volatile.Register8 // 0x04: read-to-clear
	intrOUT     volatile.Register8 // 0x05: read-to-clear
	intrIN      volatile.Register8 // 0x06: read-to-clear; bit 0 is EP0
	_           uint8
	intrUSBE    volatile.Register8 // 0x08
	intrOUTE    volatile.Register8 // 0x09
	intrINE     volatile.Register8 // 0x0a
	_           [3]uint8           // reserved byte and FRAME low/high
	index       volatile.Register8 // 0x0e: FRAME.INDEX[19:16]
	_           uint8
	ep0CSR      volatile.Register8 // 0x10
	ep0Count    volatile.Register8 // 0x11
	_           [2]uint8
	inCSR2      volatile.Register8 // 0x14: mode, ISO, DMA, AutoSet
	inCSR1      volatile.Register8 // 0x15: packet ready, stall, flush, toggle
	inMaxP      volatile.Register8 // 0x16: maximum packet size / 8
	_           uint8
	outCSR2     volatile.Register8 // 0x18: ISO, DMA, AutoClear
	outCSR1     volatile.Register8 // 0x19
	outMaxP     volatile.Register8 // 0x1a: maximum packet size / 8
	_           uint8
	outCountLow volatile.Register8 // 0x1c
	outCountHi  volatile.Register8 // 0x1d
	_           [2]uint8
	fifo        [NumberOfUSBEndpoints]struct {
		data volatile.Register8 // 0x20 + 4*ep; repeatedly access the SAME byte
		_    [3]uint8
	}
}

var py32USB = (*py32USBRegisters)(unsafe.Pointer(py32.USB))

const (
	py32EPDisabled = 0
	py32EPOut      = 1
	py32EPIn       = 2
)

const (
	py32EP0Idle = iota
	py32EP0DataIn
	py32EP0StatusIn
	py32EP0StatusOut
	py32EP0Stalled

	py32EP0OutReady     = uint8(py32.USB_EP0CSR_OUTPKTRDY)
	py32EP0InReady      = uint8(py32.USB_EP0CSR_INPKTRDY)
	py32EP0SentStall    = uint8(py32.USB_EP0CSR_SENTSTALL)
	py32EP0DataEnd      = uint8(py32.USB_EP0CSR_DATAEND)
	py32EP0SetupEnd     = uint8(py32.USB_EP0CSR_SETUPEND)
	py32EP0SendStall    = uint8(py32.USB_EP0CSR_SENDSTALL)
	py32EP0ServiceOut   = uint8(py32.USB_EP0CSR_SERVICEDOUTPKTRDY)
	py32EP0ServiceSetup = uint8(py32.USB_EP0CSR_SERVICEDSETUPEND)

	py32InReady     = uint8(py32.USB_INEPXCSR_INPKTRDY >> 8)
	py32InNotEmpty  = uint8(py32.USB_INEPXCSR_FIFONOTEMPTY >> 8)
	py32InUnderRun  = uint8(py32.USB_INEPXCSR_UNDERRUN >> 8)
	py32InFlush     = uint8(py32.USB_INEPXCSR_FLUSHFIFO >> 8)
	py32InSendStall = uint8(py32.USB_INEPXCSR_SENDSTALL >> 8)
	py32InSentStall = uint8(py32.USB_INEPXCSR_SENTSTALL >> 8)
	py32InData0     = uint8(py32.USB_INEPXCSR_CLRDATATOG >> 8)

	py32OutReady     = uint8(py32.USB_OUTEPXCSR_OUTPKTRDY >> 8)
	py32OutOverRun   = uint8(py32.USB_OUTEPXCSR_OVERRUN >> 8)
	py32OutDataError = uint8(py32.USB_OUTEPXCSR_DATAERROR >> 8)
	py32OutFlush     = uint8(py32.USB_OUTEPXCSR_FLUSHFIFO >> 8)
	py32OutSendStall = uint8(py32.USB_OUTEPXCSR_SENDSTALL >> 8)
	py32OutSentStall = uint8(py32.USB_OUTEPXCSR_SENTSTALL >> 8)
	py32OutData0     = uint8(py32.USB_OUTEPXCSR_CLRDATATOG >> 8)
)

var (
	py32EndpointDirection [NumberOfUSBEndpoints]uint8
	py32EndpointInterface [NumberOfUSBEndpoints]uint8
	py32EndpointHalt      [NumberOfUSBEndpoints]bool
	py32TxBusy            [NumberOfUSBEndpoints]bool
	py32OutPending        [NumberOfUSBEndpoints]bool
	py32USBSuspended      bool
	py32USBGeneration     volatile.Register32

	py32Control struct {
		setup        usb.Setup
		phase        uint8
		length       int
		offset       int
		zlp          bool
		last         bool
		setupPending bool
		responded    bool
		aborted      bool
		outReceived  bool
	}
)

// Configure enables native USB after endpoint and clock validation.
// Configure descriptors and handlers first.
func (dev *USBDevice) Configure(UARTConfig) {
	if dev.initcomplete {
		return
	}
	py32ValidateUSBDescriptor()

	cfgrMask := uint32(py32.RCC_CFGR_SWS_Msk | py32.RCC_CFGR_PLLSRC_Msk |
		py32.RCC_CFGR_PLLXTPRE_Msk | py32.RCC_CFGR_PLLMULL_L_Msk |
		py32.RCC_CFGR_PLLMULL_H_Msk | py32.RCC_CFGR_USBPRE_L_Msk |
		py32.RCC_CFGR_USBPRE_H_Msk)
	hsePLL := uint32(2<<py32.RCC_CFGR_SWS_Pos | py32.RCC_CFGR_PLLSRC |
		4<<py32.RCC_CFGR_PLLMULL_L_Pos)
	hsiPLL := uint32(2<<py32.RCC_CFGR_SWS_Pos | 7<<py32.RCC_CFGR_PLLMULL_L_Pos)
	clock := py32.RCC.CFGR.Get() & cfgrMask
	if CPUFrequency() != 72_000_000 || (clock != hsePLL && clock != hsiPLL) ||
		!py32.RCC.CR.HasBits(py32.RCC_CR_PLLRDY) {
		panic("PY32F403 USB: requires 72MHz PLL from HSI8 or HSE12")
	}
	if clock == hsiPLL {
		py32ConfigureHSI48()
	} else {
		py32.RCC.CFGR1.ClearBits(py32.RCC_CFGR1_USBSELHSI48)
	}

	state := interrupt.Disable()
	// USB_DM/DP are dedicated additional functions, NOT AF10 (CAN on F403).
	// Leave the GPIO drivers floating, as in Puya's USB device example.
	PA11.Configure(PinConfig{Mode: PinInput})
	PA12.Configure(PinConfig{Mode: PinInput})
	py32.RCC.APB2ENR.SetBits(py32.RCC_APB2ENR_SYSCFGEN)
	py32.RCC.APB1ENR.SetBits(py32.RCC_APB1ENR_USBEN | py32.RCC_APB1ENR_PWREN)
	py32.RCC.APB1RSTR.SetBits(py32.RCC_APB1RSTR_USBRST)
	py32.RCC.APB1RSTR.ClearBits(py32.RCC_APB1RSTR_USBRST)

	// Drain each read-to-clear byte once, before enabling interrupts.
	py32USB.intrUSB.Get()
	py32USB.intrOUT.Get()
	py32USB.intrIN.Get()
	py32USBReset()
	dev.initcomplete = true
	irq := interrupt.New(py32.IRQ_USB, handleUSBIRQ)
	irq.SetPriority(0x80) // TIM2 timekeeping can preempt USB
	irq.Enable()
	interrupt.Restore(state)
}

func py32ConfigureHSI48() {
	py32.RCC.CFGR1.SetBits(py32.RCC_CFGR1_HSI48ON)
	for retries := uint32(1_000_000); ; retries-- {
		if py32.RCC.CFGR1.HasBits(py32.RCC_CFGR1_HSI48RDY) {
			break
		}
		if retries == 0 {
			panic("PY32F403 USB: HSI48 not ready")
		}
	}
	py32.RCC.APB1ENR.SetBits(py32.RCC_APB1ENR_CTCEN)
	trim := py32.RCC.GetCFGR1_HSI48TRIM()
	// RM section 28.3.1 defines seven trim bits; the SVD mask omits bit14.
	py32.CTC.CTL0.Set(trim << py32.CTC_CTL0_TRIMVALUE_Pos)
	// RM section 28.3.2 and Puya LL_CTC_StructInit: 1kHz USB SOF.
	py32.CTC.CTL1.Set(2<<py32.CTC_CTL1_REFSEL_Pos |
		0x22<<py32.CTC_CTL1_CKLIM_Pos | (48_000 - 1))
	py32.CTC.INTC.Set(py32.CTC_INTC_CKOKIC | py32.CTC_INTC_CKWARNIC |
		py32.CTC_INTC_ERRIC | py32.CTC_INTC_EREFIC)
	py32.CTC.CTL0.SetBits(py32.CTC_CTL0_AUTOTRIM | py32.CTC_CTL0_CNTEN)
	py32.RCC.CFGR1.SetBits(py32.RCC_CFGR1_USBSELHSI48)
}

func py32USBReset() {
	py32USB.address.Set(0)
	py32USB.power.Set(uint8(py32.USB_CR_ENABLE_SUSPEND >> 8))
	py32USBSuspended = false
	py32ResetControl()
	usbStopConfiguration()
	py32CloseEndpoints()
	py32USB.index.Set(0)
	py32USB.ep0CSR.Set(0)
	py32USB.intrUSBE.Set(uint8(py32.USB_INTR_RESET | py32.USB_INTR_RESUME | py32.USB_INTR_SUSPEND))
}

func py32ResetControl() {
	py32Control.phase = py32EP0Idle
	py32Control.length = 0
	py32Control.offset = 0
	py32Control.zlp = false
	py32Control.last = false
	py32Control.setupPending = false
	py32Control.responded = false
	py32Control.aborted = false
	py32Control.outReceived = false
}

// USBConfigurationGeneration changes on reset, configuration, or interface changes.
// Check it with interrupts disabled around send and ack operations.
func USBConfigurationGeneration() uint32 {
	return py32USBGeneration.Get()
}

// Called with interrupts disabled, or from USB's ISR. Closing pipes cancels
// in-flight packets and delayed OUT acknowledgements, including on SET_CONFIG(0).
func py32CloseEndpoints() {
	USBDev.InitEndpointComplete = false
	usbConfiguration = 0
	usbSetInterface = 0
	isEndpointHalt = false
	isRemoteWakeUpEnabled = false
	py32USBGeneration.Set(py32USBGeneration.Get() + 1)
	py32USB.intrINE.Set(1) // only EP0
	py32USB.intrOUTE.Set(0)
	for ep := uint32(1); ep < NumberOfUSBEndpoints; ep++ {
		py32USB.index.Set(uint8(ep))
		py32USB.inCSR2.Set(0)
		py32USB.outCSR2.Set(0)
		py32USB.inCSR1.Set(py32InFlush | py32InData0 | py32InSendStall)
		py32USB.inCSR1.Set(py32InFlush | py32InData0 | py32InSendStall)
		py32USB.outCSR1.Set(py32OutFlush | py32OutData0 | py32OutSendStall)
		py32USB.outCSR1.Set(py32OutFlush | py32OutData0 | py32OutSendStall)
		py32USB.inMaxP.Set(0)
		py32USB.outMaxP.Set(0)
		py32EndpointDirection[ep] = py32EPDisabled
		py32EndpointHalt[ep] = false
		py32TxBusy[ep] = false
		py32OutPending[ep] = false
	}
	py32USB.index.Set(0)
}

func initEndpoint(ep, config uint32) {
	if ep == 0 && config == usb.ENDPOINT_TYPE_CONTROL {
		return // EP0's FIFO and 64-byte maximum are fixed.
	}
	if ep == 0 || ep >= NumberOfUSBEndpoints ||
		(config&0x7f != usb.ENDPOINT_TYPE_BULK && config&0x7f != usb.ENDPOINT_TYPE_INTERRUPT) {
		panic("PY32F403 USB: unsupported endpoint")
	}
	oldIndex := py32USB.index.Get()
	py32USB.index.Set(uint8(ep))
	py32EndpointHalt[ep] = false
	py32TxBusy[ep] = false
	py32OutPending[ep] = false
	if config&usb.EndpointIn != 0 {
		py32EndpointDirection[ep] = py32EPIn
		py32USB.inCSR2.Set(uint8(py32.USB_INEPXCSR_MODE))
		py32USB.inMaxP.Set(usb.EndpointPacketSize / 8)
		py32USB.inCSR1.Set(py32InFlush | py32InData0)
		py32USB.inCSR1.Set(py32InFlush | py32InData0)
		py32USB.intrINE.Set(py32USB.intrINE.Get() | 1<<ep)
	} else {
		py32EndpointDirection[ep] = py32EPOut
		py32USB.inCSR2.Set(0)  // shared physical FIFO in OUT mode
		py32USB.outCSR2.Set(0) // no AutoClear, DMA, or ISO
		py32USB.outMaxP.Set(usb.EndpointPacketSize / 8)
		py32USB.outCSR1.Set(py32OutFlush | py32OutData0)
		py32USB.outCSR1.Set(py32OutFlush | py32OutData0)
		py32USB.intrOUTE.Set(py32USB.intrOUTE.Get() | 1<<ep)
	}
	py32USB.index.Set(oldIndex)
}

// SendUSBInPacket copies one IN packet and never waits for the host.
// It returns false for invalid, unconfigured, suspended, halted, or busy endpoints.
func SendUSBInPacket(ep uint32, data []byte) bool {
	if ep&^uint32(0x87) != 0 {
		return false
	}
	ep &= 0x7f
	if ep == 0 {
		state := interrupt.Disable()
		ready := USBDev.initcomplete && py32Control.setupPending && !py32Control.responded &&
			py32Control.phase == py32EP0Idle && py32Control.setup.WLength != 0 &&
			py32Control.setup.BmRequestType&usb.REQUEST_DIRECTION == usb.REQUEST_DEVICETOHOST &&
			len(data) <= len(udd_ep_control_cache_buffer)
		if ready {
			sendUSBPacket(0, data)
		}
		interrupt.Restore(state)
		return ready
	}
	if ep >= NumberOfUSBEndpoints || len(data) > usb.EndpointPacketSize {
		return false
	}
	state := interrupt.Disable()
	oldIndex := py32USB.index.Get()
	py32USB.index.Set(uint8(ep))
	csr := py32USB.inCSR1.Get()
	ready := USBDev.InitEndpointComplete && !py32USBSuspended &&
		py32EndpointDirection[ep] == py32EPIn && !py32EndpointHalt[ep] &&
		!py32TxBusy[ep] && csr&(py32InReady|py32InNotEmpty|py32InSendStall|py32InSentStall|py32InUnderRun) == 0 &&
		py32USB.power.Get()&uint8(py32.USB_CR_RESET>>8) == 0
	if ready {
		py32WriteFIFO(ep, data)
		py32TxBusy[ep] = true
		py32USB.inCSR1.Set(py32InReady)
	}
	py32USB.index.Set(oldIndex)
	interrupt.Restore(state)
	return ready
}

// AckUsbOutTransfer releases the buffer held by DelayRxHandler.
// Stale reset acknowledgments are ignored; invalid endpoint numbers panic.
func AckUsbOutTransfer(ep uint32) {
	if ep == 0 || ep >= NumberOfUSBEndpoints {
		panic("PY32F403 USB: invalid OUT acknowledgement")
	}
	state := interrupt.Disable()
	oldIndex := py32USB.index.Get()
	if USBDev.InitEndpointComplete && py32EndpointDirection[ep] != py32EPOut {
		panic("PY32F403 USB: acknowledgement direction is not OUT")
	}
	if USBDev.InitEndpointComplete && py32EndpointDirection[ep] == py32EPOut &&
		py32OutPending[ep] && !py32EndpointHalt[ep] {
		py32USB.index.Set(uint8(ep))
		py32OutPending[ep] = false
		// AutoClear is disabled. Keeping OutPktRdy set until now makes the
		// hardware NAK subsequent OUT tokens even after we read the FIFO.
		py32USB.outCSR1.Set(0)
		py32USB.intrOUTE.Set(py32USB.intrOUTE.Get() | 1<<ep)
	}
	py32USB.index.Set(oldIndex)
	interrupt.Restore(state)
}

func py32WriteFIFO(ep uint32, data []byte) {
	for _, b := range data {
		py32USB.fifo[ep].data.Set(b)
	}
}

func py32ReadFIFO(ep uint32, data []byte) {
	for i := range data {
		data[i] = py32USB.fifo[ep].data.Get()
	}
}

func handleUSBIRQ(interrupt.Interrupt) {
	// Each interrupt byte is read-to-clear. Never read an individual flag via
	// a generated accessor, or re-read INTR while dispatching this snapshot.
	bus := py32USB.intrUSB.Get()
	out := py32USB.intrOUT.Get()
	in := py32USB.intrIN.Get()
	oldIndex := py32USB.index.Get()
	if bus&uint8(py32.USB_INTR_RESET) != 0 {
		py32USBReset()
		return // discard endpoint events belonging to the old configuration
	}
	if bus&uint8(py32.USB_INTR_SUSPEND) != 0 {
		py32USBSuspended = true
	}
	if bus&uint8(py32.USB_INTR_RESUME) != 0 {
		py32USBSuspended = false
	}
	generation := py32USBGeneration.Get()
	if in&1 != 0 {
		py32USB.index.Set(0)
		py32HandleControl()
	}
	if generation == py32USBGeneration.Get() && USBDev.InitEndpointComplete {
		for ep := uint32(1); ep < NumberOfUSBEndpoints; ep++ {
			if in&(1<<ep) != 0 && py32EndpointDirection[ep] == py32EPIn {
				py32HandleIN(ep)
			}
			if out&(1<<ep) != 0 && py32EndpointDirection[ep] == py32EPOut {
				py32HandleOUT(ep)
			}
		}
	}
	py32USB.index.Set(oldIndex)
}

func py32HandleIN(ep uint32) {
	py32USB.index.Set(uint8(ep))
	csr := py32USB.inCSR1.Get()
	if py32EndpointHalt[ep] {
		py32USB.inCSR1.Set(py32InSendStall) // clear SentStall, retain the halt
		return
	}
	if csr&(py32InSentStall|py32InSendStall|py32InUnderRun) != 0 {
		// Unexpected hardware error: surface a halt, not a false TX completion.
		USBDev.SetStallEPIn(ep)
		return
	}
	if py32TxBusy[ep] && csr&(py32InReady|py32InNotEmpty) == 0 {
		py32TxBusy[ep] = false
		if usbTxHandler[ep] != nil {
			usbTxHandler[ep]() // ISR context; no radio work or blocking
		}
	}
}

func py32HandleOUT(ep uint32) {
	py32USB.index.Set(uint8(ep))
	csr := py32USB.outCSR1.Get()
	if py32EndpointHalt[ep] {
		py32USB.outCSR1.Set(py32OutSendStall)
		return
	}
	if csr&(py32OutSentStall|py32OutSendStall|py32OutOverRun|py32OutDataError) != 0 {
		USBDev.SetStallEPOut(ep)
		return
	}
	if csr&py32OutReady == 0 || py32OutPending[ep] {
		return
	}
	count := uint16(py32USB.outCountLow.Get()) | uint16(py32USB.outCountHi.Get()&7)<<8
	if count > usb.EndpointPacketSize {
		USBDev.SetStallEPOut(ep) // do not truncate or overrun a software buffer
		return
	}
	py32ReadFIFO(ep, udd_ep_out_cache_buffer[ep][:count])
	py32OutPending[ep] = true
	py32USB.intrOUTE.Set(py32USB.intrOUTE.Get() &^ (1 << ep))
	if usbRxHandler[ep] == nil || usbRxHandler[ep](udd_ep_out_cache_buffer[ep][:count]) {
		AckUsbOutTransfer(ep)
	}
}

func (dev *USBDevice) SetStallEPIn(ep uint32) {
	py32SetEndpointHalt(ep, true, true)
}

func (dev *USBDevice) ClearStallEPIn(ep uint32) {
	py32SetEndpointHalt(ep, true, false)
}

func (dev *USBDevice) SetStallEPOut(ep uint32) {
	py32SetEndpointHalt(ep, false, true)
}

func (dev *USBDevice) ClearStallEPOut(ep uint32) {
	py32SetEndpointHalt(ep, false, false)
}

func py32SetEndpointHalt(ep uint32, in, halt bool) {
	if ep&^uint32(0x87) != 0 {
		panic("PY32F403 USB: invalid stall endpoint")
	}
	ep &= 0x7f
	if ep >= NumberOfUSBEndpoints {
		panic("PY32F403 USB: invalid stall endpoint")
	}
	state := interrupt.Disable()
	oldIndex := py32USB.index.Get()
	py32USB.index.Set(uint8(ep))
	if ep == 0 {
		if halt {
			py32StallControl()
		} else {
			py32USB.ep0CSR.Set(0)
			py32ResetControl()
		}
	} else {
		direction := uint8(py32EPOut)
		if in {
			direction = py32EPIn
		}
		if py32EndpointDirection[ep] != direction {
			panic("PY32F403 USB: stall direction is not configured")
		}
		py32EndpointHalt[ep] = halt
		py32TxBusy[ep] = false
		py32OutPending[ep] = false
		if in {
			csr := py32InFlush | py32InData0
			if halt {
				csr |= py32InSendStall
			}
			py32USB.inCSR1.Set(csr)
			py32USB.inCSR1.Set(csr)
		} else {
			csr := py32OutFlush | py32OutData0
			if halt {
				csr |= py32OutSendStall
				py32USB.intrOUTE.Set(py32USB.intrOUTE.Get() &^ (1 << ep))
			}
			py32USB.outCSR1.Set(csr)
			py32USB.outCSR1.Set(csr)
			if !halt {
				py32USB.intrOUTE.Set(py32USB.intrOUTE.Get() | 1<<ep)
			}
		}
	}
	py32USB.index.Set(oldIndex)
	interrupt.Restore(state)
}

func py32StallControl() {
	py32USB.ep0CSR.Set(py32EP0ServiceOut | py32EP0SendStall)
	py32Control.phase = py32EP0Stalled
	py32Control.setupPending = false
	py32Control.responded = true
}

func py32HandleControl() {
	csr := py32USB.ep0CSR.Get()
	if csr&py32EP0SentStall != 0 {
		py32USB.ep0CSR.Set(0) // RW0 SentStall, no replay of W1 commands
		py32ResetControl()
		csr = py32USB.ep0CSR.Get()
	}
	if csr&py32EP0SetupEnd != 0 {
		py32USB.ep0CSR.Set(py32EP0ServiceSetup)
		py32ResetControl()
		csr = py32USB.ep0CSR.Get()
		if csr&py32EP0OutReady != 0 && py32USB.ep0Count.Get() == 0 {
			// The host ended an IN data stage early with an OUT status ZLP,
			// rather than starting a new eight-byte SETUP.
			py32USB.ep0CSR.Set(py32EP0ServiceOut)
			return
		}
	}

	if py32Control.phase == py32EP0DataIn && csr&py32EP0InReady == 0 {
		if !py32Control.last {
			py32SendControlChunk()
			return
		}
		py32Control.phase = py32EP0StatusOut
		if csr&py32EP0OutReady == 0 {
			// This interrupt completed the last IN DATA packet, not the OUT
			// status transaction. Retain the phase until the next interrupt.
			return
		}
	}
	// Handle a queued SETUP after the controller finishes status handshakes.
	// PY32F403 RM section 23.3.3.6 defines the EP0 state changes.
	if py32Control.phase == py32EP0StatusIn || py32Control.phase == py32EP0StatusOut {
		if csr&py32EP0OutReady != 0 && py32USB.ep0Count.Get() == 0 {
			py32USB.ep0CSR.Set(py32EP0ServiceOut)
		}
		py32ResetControl()
		csr = py32USB.ep0CSR.Get()
	}
	if csr&py32EP0OutReady == 0 {
		return
	}
	if py32Control.phase != py32EP0Idle || py32USB.ep0Count.Get() != 8 {
		py32StallControl()
		return
	}
	py32ReadFIFO(0, udd_ep_out_cache_buffer[0][:8])
	py32ResetControl()
	py32Control.setup = usb.NewSetup(udd_ep_out_cache_buffer[0][:8])
	py32Control.setupPending = true
	setup := py32Control.setup
	ok := false
	if setup.BmRequestType&usb.REQUEST_TYPE == usb.REQUEST_STANDARD {
		ok = py32HandleStandardSetup(setup)
	} else if setup.WIndex < uint16(len(usbSetupHandler)) && usbSetupHandler[setup.WIndex] != nil {
		ok = usbSetupHandler[setup.WIndex](setup)
	}
	if py32Control.aborted {
		return // ReceiveUSBControlPacket saw a reset/new SETUP during its poll
	}
	if !ok {
		py32USB.index.Set(0)
		py32StallControl()
	} else if !py32Control.responded {
		// A handler must provide the data for a data-stage request.
		py32USB.index.Set(0)
		if setup.WLength == 0 || py32Control.outReceived {
			SendZlp()
		} else {
			py32StallControl()
		}
	}
}

// Used by the shared descriptor/handler framework. EP0 responses are copied
// into the fixed control buffer and packetized by completion interrupts.
func sendUSBPacket(ep uint32, data []byte) {
	if ep != 0 {
		panic("PY32F403 USB: use SendUSBInPacket for data endpoints")
	}
	state := interrupt.Disable()
	oldIndex := py32USB.index.Get()
	py32USB.index.Set(0)
	if py32Control.responded || len(data) > len(udd_ep_control_cache_buffer) ||
		(py32Control.setup.WLength != 0 &&
			py32Control.setup.BmRequestType&usb.REQUEST_DIRECTION == usb.REQUEST_HOSTTODEVICE &&
			!py32Control.outReceived) {
		py32StallControl()
	} else if py32Control.setup.WLength == 0 ||
		py32Control.setup.BmRequestType&usb.REQUEST_DIRECTION == usb.REQUEST_HOSTTODEVICE {
		// No-data request or completed control OUT data stage: DataEnd makes
		// hardware send the IN status ZLP at the old address. No FIFO write.
		py32USB.ep0CSR.Set(py32EP0ServiceOut | py32EP0DataEnd)
		py32Control.phase = py32EP0StatusIn
		py32Control.setupPending = false
		py32Control.responded = true
	} else {
		length := min(len(data), int(py32Control.setup.WLength))
		copy(udd_ep_control_cache_buffer[:length], data[:length])
		py32Control.length = length
		py32Control.offset = 0
		py32Control.zlp = length < int(py32Control.setup.WLength) && length%usb.EndpointPacketSize == 0
		py32Control.phase = py32EP0DataIn
		py32Control.responded = true
		if py32Control.setupPending {
			py32USB.ep0CSR.Set(py32EP0ServiceOut)
			py32Control.setupPending = false
		}
		py32SendControlChunk()
	}
	py32USB.index.Set(oldIndex)
	interrupt.Restore(state)
}

func py32SendControlChunk() {
	py32USB.index.Set(0)
	count := min(py32Control.length-py32Control.offset, usb.EndpointPacketSize)
	py32WriteFIFO(0, udd_ep_control_cache_buffer[py32Control.offset:py32Control.offset+count])
	py32Control.offset += count
	if count == 0 {
		py32Control.zlp = false
	}
	py32Control.last = py32Control.offset == py32Control.length && !py32Control.zlp
	csr := py32EP0InReady
	if py32Control.last {
		csr |= py32EP0DataEnd
	}
	py32USB.ep0CSR.Set(csr)
}

func SendZlp() {
	sendUSBPacket(0, nil)
}

func handleUSBSetAddress(setup usb.Setup) bool {
	// UPDATE is hardware-set when ADD is written and hardware-cleared at
	// transfer end (RM p582). Do not set UPDATE or change ADD after status.
	py32USB.address.Set(setup.WValueL)
	SendZlp()
	return true
}

// ReceiveUSBControlPacket polls the legacy seven-byte control OUT transfer.
// Use DelayRxHandler for bulk packets.
func ReceiveUSBControlPacket() ([cdcLineInfoSize]byte, error) {
	var data [cdcLineInfoSize]byte
	if !py32Control.setupPending ||
		py32Control.setup.BmRequestType&usb.REQUEST_DIRECTION != usb.REQUEST_HOSTTODEVICE ||
		py32Control.setup.WLength != cdcLineInfoSize {
		return data, ErrUSBBytesRead
	}
	py32USB.index.Set(0)
	py32USB.ep0CSR.Set(py32EP0ServiceOut)
	py32Control.setupPending = false
	// Bound the number of peripheral polls even in an ISR, where a normal
	// millisecond SysTick-based timeout may not advance.
	for retries := CPUFrequency() / 200; retries != 0; retries-- {
		csr := py32USB.ep0CSR.Get()
		if csr&(py32EP0SetupEnd|py32EP0SentStall) != 0 ||
			py32USB.power.Get()&uint8(py32.USB_CR_RESET>>8) != 0 {
			py32Control.aborted = true
			return data, ErrUSBBytesRead
		}
		if csr&py32EP0OutReady != 0 {
			if py32USB.ep0Count.Get() != cdcLineInfoSize {
				return data, ErrUSBBytesRead
			}
			py32ReadFIFO(0, data[:])
			py32Control.outReceived = true
			return data, nil
		}
	}
	return data, ErrUSBReadTimeout
}
