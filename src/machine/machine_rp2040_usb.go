//go:build rp2040

package machine

import (
	"device/rp2"
	"machine/usb"
	"runtime/interrupt"
)

// Configure the USB peripheral. The config is here for compatibility with the UART interface.
func (dev *USBDevice) Configure(config UARTConfig) {
	// Reset usb controller
	rp2.ResetBlocks(rp2.RESETS_RESET_USBCTRL)
	rp2.UnresetBlocksWait(rp2.RESETS_RESET_USBCTRL)

	// Clear any previous state in dpram just in case
	_usbDPSRAM.clear()

	// Enable USB interrupt at processor
	rp2.USB.INTE.Set(0)
	setInterruptCore0(interrupt.New(rp2.IRQ_USBCTRL_IRQ, handleUSBIRQ), 0x00, true)

	// Mux the controller to the onboard usb phy
	rp2.USB.USB_MUXING.Set(rp2.USB_USB_MUXING_TO_PHY | rp2.USB_USB_MUXING_SOFTCON)

	// Force VBUS detect so the device thinks it is plugged into a host
	rp2.USB.USB_PWR.Set(rp2.USB_USB_PWR_VBUS_DETECT | rp2.USB_USB_PWR_VBUS_DETECT_OVERRIDE_EN)

	// Enable the USB controller in device mode.
	rp2.USB.MAIN_CTRL.Set(rp2.USB_MAIN_CTRL_CONTROLLER_EN)

	// Enable an interrupt per EP0 transaction
	rp2.USB.SIE_CTRL.Set(rp2.USB_SIE_CTRL_EP0_INT_1BUF)

	// Enable interrupts for when a buffer is done, when the bus is reset,
	// and when a setup packet is received
	rp2.USB.INTE.Set(rp2.USB_INTE_BUFF_STATUS |
		rp2.USB_INTE_BUS_RESET |
		rp2.USB_INTE_SETUP_REQ)

	// Present full speed device by enabling pull up on DP
	dev.Attach()
}

// Attach connects the device to the USB bus by enabling the DP pull-up,
// allowing the host to detect and enumerate it. It can be used together with
// Detach to delay enumeration until the USB configuration (device
// identifiers, classes, ...) is complete.
func (dev *USBDevice) Attach() {
	rp2.USB.SIE_CTRL.SetBits(rp2.USB_SIE_CTRL_PULLUP_EN)
}

// Detach disconnects the device from the USB bus by disabling the DP pull-up.
// To the host this appears as if the device was unplugged. A subsequent
// Attach makes the host enumerate the device again.
func (dev *USBDevice) Detach() {
	rp2.USB.SIE_CTRL.ClearBits(rp2.USB_SIE_CTRL_PULLUP_EN)
}

func handleUSBIRQ(intr interrupt.Interrupt) {
	status := rp2.USB.INTS.Get()

	if status&rp2.USB_INTS_BUS_RESET != 0 {
		handleUSBBusReset()
		return
	}

	// Setup packet received
	if (status & rp2.USB_INTS_SETUP_REQ) > 0 {
		// Retire old data completions before SET_CONFIGURATION can restart the class.
		if !USBDev.InitEndpointComplete {
			rp2.USB.BUFF_STATUS.Set(^usbEP0BufferStatusMask)
		}
		rp2.USB.SIE_STATUS.Set(rp2.USB_SIE_STATUS_SETUP_REC)
		setup := usb.NewSetup(_usbDPSRAM.setupBytes())
		// SETUP supersedes the previous transfer before the handler can arm EP0 IN.
		rp2.USB.BUFF_STATUS.Set(usbEP0InBufferStatus)
		discardEP0Continuation()
		if !handleRP2Setup(setup, rp2.USB.ADDR_ENDP.HasBits(rp2.USB_ADDR_ENDP_ADDRESS_Msk)) {
			USBDev.SetStallEPIn(0)
		}
	}

	if rp2.USB.INTS.HasBits(rp2.USB_INTS_BUS_RESET) {
		return
	}

	// Buffer status, one or more buffers have completed
	if (status & rp2.USB_INTS_BUFF_STATUS) > 0 {
		s2 := rp2.USB.BUFF_STATUS.Get()
		rp2.USB.BUFF_STATUS.Set(s2)
		if !USBDev.InitEndpointComplete {
			s2 &= usbEP0BufferStatusMask
		}
		if s2 == 0 {
			return
		}
		if s2&usbEP0InBufferStatus != 0 && sendOnEP0DATADONE.offset > 0 {
			ep := uint32(0)
			data := sendOnEP0DATADONE.data
			count := len(data) - sendOnEP0DATADONE.offset
			if ep == 0 && count > usb.EndpointPacketSize {
				count = usb.EndpointPacketSize
			}

			sendViaEPIn(ep, data[sendOnEP0DATADONE.offset:], count)
			sendOnEP0DATADONE.offset += count
			if sendOnEP0DATADONE.offset == len(data) {
				sendOnEP0DATADONE.offset = 0
			}
		}

		// OUT (PC -> rp2040)
		for i := 0; i < 16; i++ {
			if s2&(1<<(i*2+1)) > 0 {
				buf := handleEndpointRx(uint32(i))
				if usbRxHandler[i] == nil || usbRxHandler[i](buf) {
					AckUsbOutTransfer(uint32(i))
				}
			}
		}

		// IN (rp2040 -> PC)
		for i := 0; i < 16; i++ {
			if s2&(1<<(i*2)) > 0 {
				if usbTxHandler[i] != nil {
					usbTxHandler[i]()
				}
			}
		}

	}

	if (status & rp2.USB_INTS_DEV_SUSPEND) > 0 {
		rp2.USB.SIE_STATUS.Set(rp2.USB_SIE_STATUS_SUSPENDED)
		bootloaderSuspend()
	}

	// Start of frame, once per millisecond
	if (status & rp2.USB_INTS_DEV_SOF) > 0 {
		rp2.USB.SOF_RD.Get() // clears the interrupt
		bootloaderFrame()
	}
}

func handleUSBBusReset() {
	// A pending SETUP may have arrived after reset. Leave its interrupt pending.
	rp2.USB.SIE_STATUS.Set(rp2.USB_SIE_STATUS_BUS_RESET)
	discardEP0Continuation()
	usbStopConfiguration()
	usbUpdateConfigurationState(0, true)
	disableUSBDataEndpoints()
	rp2.USB.BUFF_STATUS.Set(rp2.USB.BUFF_STATUS.Get())

	// While detached the bus stays in SE0, so the workaround would wait forever.
	// https://github.com/hathach/tinyusb/pull/700
	if rp2.USB.SIE_CTRL.Get()&rp2.USB_SIE_CTRL_PULLUP_EN != 0 {
		fixRP2040UsbDeviceEnumeration()
	}

	rp2.USB.ADDR_ENDP.Set(0)
	initEndpoint(0, usb.ENDPOINT_TYPE_CONTROL)
}

func handleUSBSetAddress(setup usb.Setup) bool {
	// Using 570μs timeout which is exactly the same as SAMD21.
	const ackTimeout = 570

	rp2.USB.SIE_STATUS.Set(rp2.USB_SIE_STATUS_ACK_REC)
	sendUSBPacket(0, nil)

	// Wait for transfer to complete with a timeout.
	t := timer.timeElapsed()
	for (rp2.USB.SIE_STATUS.Get() & rp2.USB_SIE_STATUS_ACK_REC) == 0 {
		if dt := timer.timeElapsed() - t; dt >= ackTimeout {
			return false
		}
	}

	// Set the device address to that requested by host.
	rp2.USB.ADDR_ENDP.Set(uint32(setup.WValueL) & rp2.USB_ADDR_ENDP_ADDRESS_Msk)
	return true
}

func enableFrameInterrupts() {
	// Clear a suspend state from before the request.
	rp2.USB.SIE_STATUS.Set(rp2.USB_SIE_STATUS_SUSPENDED)
	rp2.USB.INTE.SetBits(rp2.USB_INTE_DEV_SOF | rp2.USB_INTE_DEV_SUSPEND)
}

func disableFrameInterrupts() {
	rp2.USB.INTE.ClearBits(rp2.USB_INTE_DEV_SOF | rp2.USB_INTE_DEV_SUSPEND)
}

func armEPZeroStall() {
	rp2.USB.EP_STALL_ARM.Set(rp2.USB_EP_STALL_ARM_EP0_IN)
}
