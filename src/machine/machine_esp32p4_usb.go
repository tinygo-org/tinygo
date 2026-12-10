//go:build esp32p4

package machine

import (
	"device/esp"
)

// USB Serial/JTAG controller. The ROM has already set up the clocks and pads.

// configure disables the interrupts that the ROM can leave on.
func (usbdev *USB_DEVICE) configure(config UARTConfig) error {
	usbdev.Bus.INT_ENA.Set(0)
	usbdev.Bus.INT_CLR.Set(0xffffffff)
	return nil
}

func (usbdev *USB_DEVICE) WriteByte(c byte) error {
	if !usbdev.waitWritable() {
		return errUSBCouldNotWriteAllData
	}
	usbdev.Bus.EP1.Set(uint32(c))
	if c == '\n' {
		usbdev.flush()
	} else {
		usbdev.txPending = true
	}
	return nil
}

func (usbdev *USB_DEVICE) Write(data []byte) (n int, err error) {
	for i, c := range data {
		if !usbdev.waitWritable() {
			return i, errUSBCouldNotWriteAllData
		}
		usbdev.Bus.EP1.Set(uint32(c))
	}
	if len(data) > 0 {
		usbdev.flush()
	}
	return len(data), nil
}

// waitWritable returns false if the EP1 FIFO stays full because no host reads it.
func (usbdev *USB_DEVICE) waitWritable() bool {
	if usbdev.Bus.EP1_CONF.HasBits(esp.USB_DEVICE_EP1_CONF_SERIAL_IN_EP_DATA_FREE) {
		usbdev.txStalled = false
		return true
	}
	if usbdev.txStalled {
		return false
	}
	usbdev.Bus.EP1_CONF.Set(esp.USB_DEVICE_EP1_CONF_WR_DONE)
	for i := 0; i < 50000; i++ {
		if usbdev.Bus.EP1_CONF.HasBits(esp.USB_DEVICE_EP1_CONF_SERIAL_IN_EP_DATA_FREE) {
			return true
		}
	}
	usbdev.txStalled = true
	return false
}

// Buffered returns the number of received bytes.
func (usbdev *USB_DEVICE) Buffered() int {
	usbdev.ensureConfigured()
	if usbdev.txPending {
		usbdev.flush()
	}
	usbdev.receive()
	return int(usbRxBuffer.Used())
}

// flush sends the data in the EP1 FIFO to the host.
func (usbdev *USB_DEVICE) flush() {
	usbdev.Bus.EP1_CONF.Set(esp.USB_DEVICE_EP1_CONF_WR_DONE)
	usbdev.txPending = false
}
