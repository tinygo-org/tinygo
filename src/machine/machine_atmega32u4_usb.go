//go:build avr && atmega32u4

package machine

import (
	"device/avr"
	"machine/usb"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// Section and page numbers refer to the ATmega16U4/32U4 datasheet, 7766J.
// https://ww1.microchip.com/downloads/en/DeviceDoc/Atmel-7766-8-bit-AVR-ATmega16U4-32U4_Datasheet.pdf

const NumberOfUSBEndpoints = 7

// usbTransBufferSize limits USB strings to 31 characters to save RAM.
const usbTransBufferSize = 64

var (
	// usbControlLength is wLength of the current control request.
	usbControlLength uint16

	// usbControlReplied is set once the current control request has a reply.
	usbControlReplied bool
)

// newEndpointBuffer returns the same buffer for all endpoints to save RAM.
// Packets stay in the USB FIFO until the interrupt handler copies them.
func newEndpointBuffer() *[64]uint8 {
	return &udd_ep0_out_cache_buffer
}

// Configure the USB peripheral. The config is here for compatibility with the UART interface.
func (dev *USBDevice) Configure(config UARTConfig) {
	if dev.initcomplete {
		return
	}

	// Power on in the order of section 21.12, page 266.
	avr.UHWCON.Set(avr.UHWCON_UVREGE)

	// The PLL needs an 8MHz input and a 48MHz output, see section 6.11.5, page 40.
	avr.PLLFRQ.Set(avr.PLLFRQ_PDIV2)
	var prescaler uint8
	if CPUFrequency() == 16e6 {
		prescaler = avr.PLLCSR_PINDIV
	}
	avr.PLLCSR.Set(prescaler)
	avr.PLLCSR.Set(prescaler | avr.PLLCSR_PLLE)
	for !avr.PLLCSR.HasBits(avr.PLLCSR_PLOCK) {
	}

	avr.USBCON.Set(avr.USBCON_USBE | avr.USBCON_FRZCLK)
	avr.USBCON.Set(avr.USBCON_USBE | avr.USBCON_OTGPADE)

	usbDeinitEndpoints = disableUSBDataEndpoints
	interrupt.New(avr.IRQ_USB_GEN, handleUSBGeneralInterrupt).Enable()
	interrupt.New(avr.IRQ_USB_COM, handleUSBEndpointInterrupt).Enable()
	avr.UDIEN.Set(avr.UDIEN_EORSTE)

	dev.Attach()
	dev.initcomplete = true
}

// Attach connects the device to the USB bus, allowing the host to detect and
// enumerate it.
func (dev *USBDevice) Attach() {
	avr.UDCON.ClearBits(avr.UDCON_DETACH)
}

// Detach disconnects the device from the USB bus. A subsequent Attach makes the
// host enumerate the device again.
func (dev *USBDevice) Detach() {
	avr.UDCON.SetBits(avr.UDCON_DETACH)
}

func handleUSBGeneralInterrupt(interrupt.Interrupt) {
	flags := avr.UDINT.Get()
	avr.UDINT.Set(0)
	if flags&avr.UDINT_EORSTI != 0 {
		usbStopConfiguration()
		usbUpdateConfigurationState(0, true)
		initEndpoint(0, usb.ENDPOINT_TYPE_CONTROL)
	}
}

func handleUSBEndpointInterrupt(interrupt.Interrupt) {
	pending := avr.UEINT.Get()
	for ep := uint8(0); ep < NumberOfUSBEndpoints; ep++ {
		if pending&(1<<ep) == 0 {
			continue
		}
		avr.UENUM.Set(ep)
		flags := avr.UEINTX.Get() & avr.UEIENX.Get()
		switch {
		case flags&avr.UEINTX_RXSTPI != 0:
			handleUSBSetup()

		case flags&avr.UEINTX_RXOUTI != 0:
			avr.UEINTX.Set(^uint8(avr.UEINTX_RXOUTI))
			buf := udd_ep0_out_cache_buffer[:min(avr.UEBCLX.Get(), usb.EndpointPacketSize)]
			readUSBFIFO(buf)
			if usbRxHandler[ep] == nil || usbRxHandler[ep](buf) {
				AckUsbOutTransfer(uint32(ep))
			}

		case flags&avr.UEINTX_TXINI != 0:
			// TXINI stays set while the bank is free.
			avr.UEIENX.Set(0)
			if usbTxHandler[ep] != nil {
				usbTxHandler[ep]()
			}
		}
	}
}

func handleUSBSetup() {
	buf := udd_ep0_out_cache_buffer[:8]
	readUSBFIFO(buf)
	setup := usb.NewSetup(buf)

	// Also drop the status stage of the previous request.
	avr.UEINTX.Set(^uint8(avr.UEINTX_RXSTPI | avr.UEINTX_RXOUTI))
	usbControlLength = setup.WLength
	usbControlReplied = false

	ok := false
	if setup.BmRequestType&usb.REQUEST_TYPE == usb.REQUEST_STANDARD {
		ok = handleStandardSetup(setup)
	} else if setup.WIndex < uint16(len(usbSetupHandler)) && usbSetupHandler[setup.WIndex] != nil {
		ok = usbSetupHandler[setup.WIndex](setup)
	}

	if ok && !usbControlReplied && setup.BmRequestType&usb.REQUEST_DIRECTION == usb.REQUEST_HOSTTODEVICE {
		SendZlp()
	}
	if !ok || !usbControlReplied {
		USBDev.SetStallEPIn(0)
	}
}

func handleUSBSetAddress(setup usb.Setup) bool {
	// Enable the address after the status stage, see section 22.7, page 272.
	addr := setup.WValueL & avr.UDADDR_UADD_Msk
	avr.UDADDR.Set(addr)
	SendZlp()
	if waitUSBControl(avr.UEINTX_TXINI) == 0 {
		return false
	}
	avr.UDADDR.Set(addr | avr.UDADDR_ADDEN)
	return true
}

func initEndpoint(ep, config uint32) {
	// Activate the endpoint as in section 22.6, page 271.
	avr.UENUM.Set(uint8(ep))
	avr.UECONX.Set(avr.UECONX_EPEN)

	// The endpoint types have the same values as EPTYPE.
	cfg := uint8(config&usb.ENDPOINT_TYPE_INTERRUPT) << 6
	if config&usb.EndpointIn != 0 {
		cfg |= avr.UECFG0X_EPDIR
	}
	avr.UECFG0X.Set(cfg)

	// One bank of 64 bytes.
	avr.UECFG1X.Set(avr.UECFG1X_EPSIZE0 | avr.UECFG1X_EPSIZE1 | avr.UECFG1X_ALLOC)

	switch {
	case ep == 0:
		avr.UEIENX.Set(avr.UEIENX_RXSTPE)
	case config&usb.EndpointIn != 0:
		avr.UEIENX.Set(0) // enabled by SendUSBInPacket
	default:
		avr.UEIENX.Set(avr.UEIENX_RXOUTE)
	}
}

// disableUSBDataEndpoints frees the FIFO memory, because it must be allocated in
// increasing endpoint order. See section 21.9, page 263.
func disableUSBDataEndpoints() bool {
	for _, entry := range endPoints {
		if entry.Endpoint != usb.CONTROL_ENDPOINT {
			avr.UENUM.Set(uint8(entry.Endpoint))
			avr.UEIENX.Set(0)
			avr.UECONX.Set(avr.UECONX_STALLRQC)
			avr.UECFG1X.Set(0)
		}
	}
	avr.UENUM.Set(0)
	return true
}

// SendUSBInPacket sends a packet for USB (interrupt in / bulk in).
func SendUSBInPacket(ep uint32, data []byte) bool {
	if ep == 0 {
		sendUSBPacket(0, data)
		return true
	}

	mask := interrupt.Disable()
	avr.UENUM.Set(uint8(ep))
	free := avr.UEINTX.HasBits(avr.UEINTX_TXINI)
	if free {
		// Writing 1 to RXOUTI would kill the bank, see section 22.18.2, page 290.
		avr.UEINTX.Set(^uint8(avr.UEINTX_TXINI | avr.UEINTX_RXOUTI))
		writeUSBFIFO(data[:min(len(data), usb.EndpointPacketSize)])
		avr.UEIENX.Set(avr.UEIENX_TXINE)
		avr.UEINTX.Set(^uint8(avr.UEINTX_FIFOCON | avr.UEINTX_RXOUTI))
	}
	interrupt.Restore(mask)
	return free
}

// sendUSBPacket sends the reply to a control request. It blocks until the last
// packet is in the FIFO. The endpoint is always 0.
func sendUSBPacket(ep uint32, data []byte) {
	usbControlReplied = true
	avr.UENUM.Set(0)

	// A reply shorter than wLength must end with a short packet.
	short := len(data) < int(usbControlLength)
	for {
		// RXOUTI means that the host ended the data stage, see section 22.12.2, page 275.
		if waitUSBControl(avr.UEINTX_TXINI|avr.UEINTX_RXOUTI|avr.UEINTX_RXSTPI) != avr.UEINTX_TXINI {
			return
		}
		n := min(len(data), usb.EndpointPacketSize)
		writeUSBFIFO(data[:n])
		avr.UEINTX.Set(^uint8(avr.UEINTX_TXINI))
		data = data[n:]
		if len(data) == 0 && (n < usb.EndpointPacketSize || !short) {
			return
		}
	}
}

// SendZlp replies to a control request with a zero-length packet.
func SendZlp() {
	sendUSBPacket(0, nil)
}

// waitUSBControl waits until endpoint 0 has any of the flags and returns them. It
// returns 0 after about 50ms.
func waitUSBControl(flags uint8) uint8 {
	for timeout := uint16(0xffff); timeout > 0; timeout-- {
		if set := avr.UEINTX.Get() & flags; set != 0 {
			return set
		}
	}
	return 0
}

func ReceiveUSBControlPacket() ([cdcLineInfoSize]byte, error) {
	var b [cdcLineInfoSize]byte
	avr.UENUM.Set(0)
	if waitUSBControl(avr.UEINTX_RXOUTI) == 0 {
		return b, ErrUSBReadTimeout
	}
	n := avr.UEBCLX.Get()
	if n == cdcLineInfoSize {
		readUSBFIFO(b[:])
	}
	avr.UEINTX.Set(^uint8(avr.UEINTX_RXOUTI))
	if n != cdcLineInfoSize {
		return b, ErrUSBBytesRead
	}
	return b, nil
}

// AckUsbOutTransfer is called to acknowledge the completion of a USB OUT transfer.
func AckUsbOutTransfer(ep uint32) {
	mask := interrupt.Disable()
	avr.UENUM.Set(uint8(ep))
	avr.UEINTX.Set(^uint8(avr.UEINTX_FIFOCON))
	interrupt.Restore(mask)
}

func readUSBFIFO(data []byte) {
	for i := range data {
		data[i] = avr.UEDATX.Get()
	}
}

func writeUSBFIFO(data []byte) {
	for _, c := range data {
		avr.UEDATX.Set(c)
	}
}

func (dev *USBDevice) SetStallEPIn(ep uint32) {
	if ep == 0 {
		usbControlReplied = true
	}
	setUSBStall(ep, avr.UECONX_STALLRQ)
}

func (dev *USBDevice) SetStallEPOut(ep uint32) {
	dev.SetStallEPIn(ep)
}

func (dev *USBDevice) ClearStallEPIn(ep uint32) {
	setUSBStall(ep, avr.UECONX_STALLRQC|avr.UECONX_RSTDT)
}

func (dev *USBDevice) ClearStallEPOut(ep uint32) {
	dev.ClearStallEPIn(ep)
}

func setUSBStall(ep uint32, bits uint8) {
	mask := interrupt.Disable()
	avr.UENUM.Set(uint8(ep))
	avr.UECONX.Set(avr.UECONX_EPEN | bits)
	interrupt.Restore(mask)
}

// EnterBootloader resets the chip into the Caterina bootloader.
func EnterBootloader() {
	interrupt.Disable()

	// Old bootloaders read the key at 0x0800 and new ones at the end of RAM.
	// https://github.com/arduino/ArduinoCore-avr/blob/master/cores/arduino/USBCore.h
	const key = 0x7777
	volatile.StoreUint16((*uint16)(unsafe.Pointer(uintptr(0x0800))), key)
	volatile.StoreUint16((*uint16)(unsafe.Pointer(uintptr(0x0afe))), key)

	// Reset with the watchdog after 16ms, see section 8.9, page 55.
	avr.WDTCSR.Set(avr.WDTCSR_WDCE | avr.WDTCSR_WDE)
	avr.WDTCSR.Set(avr.WDTCSR_WDE)
	for {
	}
}
