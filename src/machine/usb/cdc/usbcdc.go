//go:build baremetal

package cdc

import (
	"errors"
	"internal/byteorder"
	"machine"
	"machine/usb"
	"runtime/interrupt"
	"sync/atomic"
	_ "unsafe"
)

var (
	ErrBufferEmpty = errors.New("USB-CDC buffer empty")
)

const cdcLineInfoSize = 7

type cdcLineInfo struct {
	dwDTERate   uint32
	bCharFormat uint8
	bParityType uint8
	bDataBits   uint8
	lineState   uint8
}

// USBCDC is the USB CDC aka serial over USB interface.
type USBCDC struct {
	tx ring512
	rx ring512

	// Serialize configuration changes with transfer processing.
	lifecycleLock atomic.Uint32
	running       bool

	// inflight is the number of bytes currently submitted to the USB IN endpoint.
	inflight atomic.Uint32

	// needZLP is set when the last packet was full size, so the transfer is not yet ended.
	needZLP bool

	// txActive is the TX-pump ownership flag: 0 = idle, 1 = a pump owns the TX
	// path. Claimed once (kickTx, CAS 0->1), held across every in-flight packet
	// and the TX-complete IRQ, and released only when the ring drains. While it
	// is set, kickTx's CAS fails and no second pump starts, which serializes the
	// pump against Write across cores. Same model as Linux NAPI_STATE_SCHED:
	// held across completion, dropped only with a recheck
	// (Documentation/networking/napi.rst).
	txActive atomic.Uint32

	// rxHeld is an OUT packet that did not fit in rx. The endpoint is not
	// re-armed until it fits, so the host is NAKed instead of losing data.
	rxHeld [usb.EndpointPacketSize]byte
	// rxHeldState is 0, or a hold generation in the upper bits and the held length
	// plus one in the low byte. The generation stops a stale reader matching a newer hold.
	rxHeldState atomic.Uint32
	rxHeldGen   uint32

	rbuf [1]byte
	wbuf [1]byte
}

// zlpInflight marks a zero-length packet in inflight.
const zlpInflight = ^uint32(0)

var (
	// USB is a USB CDC interface.
	USB *USBCDC

	usbLineInfo = cdcLineInfo{115200, 0x00, 0x00, 0x08, 0x00}
)

// Read from the RX buffer.
func (usbcdc *USBCDC) Read(data []byte) (n int, err error) {
	data1, data2 := usbcdc.rx.Peek()
	n += copy(data, data1)
	n += copy(data[n:], data2)
	usbcdc.rx.Discard(uint32(n))
	usbcdc.releaseRx()
	return n, nil
}

// ReadByte reads a single byte from the RX buffer.
// If there is no data in the buffer, returns an error.
func (usbcdc *USBCDC) ReadByte() (byte, error) {
	c, ok := usbcdc.rx.getByte()
	if !ok {
		return 0, ErrBufferEmpty
	}
	usbcdc.releaseRx()
	return c, nil
}

// Buffered returns the number of bytes currently stored in the RX buffer.
func (usbcdc *USBCDC) Buffered() int {
	return int(usbcdc.rx.readable())
}

// Receive handles adding data to the UART's data buffer.
// Usually called by the IRQ handler for a machine.
func (usbcdc *USBCDC) Receive(data byte) {
	usbcdc.rbuf[0] = data
	usbcdc.rx.Put(usbcdc.rbuf[:])
}

// Configure the USB CDC interface. The config is here for compatibility with the UART interface.
func (usbcdc *USBCDC) Configure(config machine.UARTConfig) error {
	return nil
}

// Flush flushes buffered data.
func (usbcdc *USBCDC) Flush() {
	for usbcdc.tx.Used() > 0 || usbcdc.txActive.Load() != 0 {
		gosched()
	}
}

// Write data to the USBCDC. Goroutines on any core may call it at once.
func (usbcdc *USBCDC) Write(data []byte) (n int, err error) {
	locked := lockTx()
	n, err = usbcdc.write(data)
	unlockTx(locked)
	return n, err
}

func (usbcdc *USBCDC) write(data []byte) (n int, err error) {
	n = len(data)
	if usbLineInfo.lineState <= 0 {
		return n, nil
	}
	for len(data) > 0 {
		tosend := min(len(data), int(usbcdc.tx.Free()))
		if tosend == 0 {
			if usbLineInfo.lineState <= 0 {
				return n, nil
			}
			gosched()
			continue
		}
		usbcdc.tx.Put(data[:tosend])
		data = data[tosend:]
		usbcdc.kickTx()
	}
	return n, nil
}

// kickTx starts an idle TX pump. An active pump drains newly queued data.
// See the recheck in sendFromRing.
func (usbcdc *USBCDC) kickTx() {
	if machine.USBDev.UsesConfigurationLifecycle() {
		usbcdc.kickTxConfigured()
		return
	}
	usbcdc.startTx()
}

func (usbcdc *USBCDC) kickTxConfigured() {
	state := usbcdc.lockLifecycle()
	if usbcdc.running {
		usbcdc.startTx()
	}
	usbcdc.unlockLifecycle(state)
}

func (usbcdc *USBCDC) startTx() {
	if !usbcdc.txActive.CompareAndSwap(0, 1) {
		return
	}
	usbcdc.sendFromRing()
}

func (usbcdc *USBCDC) lockLifecycle() interrupt.State {
	for {
		state := interrupt.Disable()
		if usbcdc.lifecycleLock.CompareAndSwap(0, 1) {
			return state
		}
		interrupt.Restore(state)
	}
}

func (usbcdc *USBCDC) unlockLifecycle(state interrupt.State) {
	usbcdc.lifecycleLock.Store(0)
	interrupt.Restore(state)
}

func (usbcdc *USBCDC) txhandler() {
	if machine.USBDev.UsesConfigurationLifecycle() {
		usbcdc.completeTxConfigured()
		return
	}
	usbcdc.completeTx()
}

func (usbcdc *USBCDC) completeTxConfigured() {
	state := usbcdc.lockLifecycle()
	if usbcdc.running {
		usbcdc.completeTx()
	}
	usbcdc.unlockLifecycle(state)
}

func (usbcdc *USBCDC) completeTx() {
	// The TX completion IRQ already owns the pump.
	// Reclaiming it with a CAS here would stall the chain.
	inflight := usbcdc.inflight.Load()
	if inflight == 0 {
		return
	}
	if inflight != zlpInflight {
		usbcdc.tx.Discard(inflight)
	}
	usbcdc.inflight.Store(0)
	usbcdc.sendFromRing()
}

// sendFromRing runs one step of the TX pump: submit one IN packet, or release the
// pump if the ring is empty. Precondition: txActive == 1 (from kickTx's CAS, or
// still held from the previous packet when entered via txhandler).
func (usbcdc *USBCDC) sendFromRing() {
	for {
		d1, _ := usbcdc.tx.Peek()
		if len(d1) == 0 && usbcdc.needZLP {
			// A bulk transfer ends on a short or zero-length packet. USB 2.0 section 5.8.3.
			usbcdc.needZLP = false
			usbcdc.inflight.Store(zlpInflight)
			machine.SendUSBInPacket(cdcEndpointIn, usbcdc.wbuf[:0])
			return
		}
		if len(d1) == 0 {
			// Release the pump, then re-scan the ring: closes the missed-wakeup
			// race where Write Put()s data and kickTx's CAS then fails (txActive
			// still set), leaving the data for this pump to drain. The Store(0)
			// is ordered before the Used() load -- and, in the producer, Put()
			// before its CAS -- by the sequential consistency of Go's atomics, so
			// neither side misses the other (assumes the ring's accesses are
			// atomic too). cf. napi_complete_done() clearing NAPI_STATE_SCHED
			// then rechecking.
			usbcdc.txActive.Store(0)
			if usbcdc.tx.Used() == 0 {
				return // ring empty and pump released; done
			}
			if !usbcdc.txActive.CompareAndSwap(0, 1) {
				return // another producer re-claimed the pump; let it run
			}
			continue // re-claimed; re-peek and keep pumping
		}

		chunk := d1[:min(usb.EndpointPacketSize, len(d1))]
		usbcdc.needZLP = len(chunk) == usb.EndpointPacketSize
		usbcdc.inflight.Store(uint32(len(chunk)))
		machine.SendUSBInPacket(cdcEndpointIn, chunk)
		return // in flight; txActive stays set, txhandler continues
	}
}

// WriteByte writes a byte of data to the USB CDC interface.
func (usbcdc *USBCDC) WriteByte(c byte) error {
	locked := lockTx()
	usbcdc.wbuf[0] = c
	usbcdc.write(usbcdc.wbuf[:])
	unlockTx(locked)
	return nil
}

func (usbcdc *USBCDC) DTR() bool {
	return (usbLineInfo.lineState & usb_CDC_LINESTATE_DTR) > 0
}

func (usbcdc *USBCDC) RTS() bool {
	return (usbLineInfo.lineState & usb_CDC_LINESTATE_RTS) > 0
}

func cdcCallbackRx(b []byte) bool {
	if machine.USBDev.UsesConfigurationLifecycle() {
		return USB.receivePacketConfigured(b)
	}
	return USB.receivePacket(b)
}

func (usbcdc *USBCDC) receivePacketConfigured(b []byte) bool {
	state := usbcdc.lockLifecycle()
	received := usbcdc.running && usbcdc.receivePacket(b)
	usbcdc.unlockLifecycle(state)
	return received
}

func (usbcdc *USBCDC) receivePacket(b []byte) bool {
	if usbcdc.rx.Put(b) {
		return true
	}
	n := copy(usbcdc.rxHeld[:], b)
	usbcdc.rxHeldGen++
	usbcdc.rxHeldState.Store(usbcdc.rxHeldGen<<8 | uint32(n+1))
	// A reader on another core may have drained rx before rxHeldState was set.
	return usbcdc.takeHeld()
}

// takeHeld moves the held packet into rx if it fits. The CAS lets only one of
// the interrupt and the reader take a given hold.
func (usbcdc *USBCDC) takeHeld() bool {
	h := usbcdc.rxHeldState.Load()
	n := h&0xff - 1
	if h == 0 || usbcdc.rx.Free() < n {
		return false
	}
	if !usbcdc.rxHeldState.CompareAndSwap(h, 0) {
		return false
	}
	usbcdc.rx.Put(usbcdc.rxHeld[:n])
	return true
}

// releaseRx re-arms the endpoint once the held packet is in rx. The endpoint
// raises no interrupt while it is not armed.
func (usbcdc *USBCDC) releaseRx() {
	if machine.USBDev.UsesConfigurationLifecycle() {
		usbcdc.releaseRxConfigured()
		return
	}
	usbcdc.rearmRx()
}

func (usbcdc *USBCDC) releaseRxConfigured() {
	state := usbcdc.lockLifecycle()
	if usbcdc.running {
		usbcdc.rearmRx()
	}
	usbcdc.unlockLifecycle(state)
}

func (usbcdc *USBCDC) rearmRx() {
	if usbcdc.takeHeld() {
		machine.AckUsbOutTransfer(cdcEndpointOut)
	}
}

var cdcSetupBuff [cdcLineInfoSize]byte

func cdcSetup(setup usb.Setup) bool {
	if setup.BmRequestType == usb_REQUEST_DEVICETOHOST_CLASS_INTERFACE {
		if setup.BRequest == usb_CDC_GET_LINE_CODING {
			byteorder.LEPutUint32(cdcSetupBuff[:], usbLineInfo.dwDTERate)
			cdcSetupBuff[4] = byte(usbLineInfo.bCharFormat)
			cdcSetupBuff[5] = byte(usbLineInfo.bParityType)
			cdcSetupBuff[6] = byte(usbLineInfo.bDataBits)

			machine.SendUSBInPacket(0, cdcSetupBuff[:])
			return true
		}
	}

	if setup.BmRequestType == usb_REQUEST_HOSTTODEVICE_CLASS_INTERFACE {
		if setup.BRequest == usb_CDC_SET_LINE_CODING {
			b, err := machine.ReceiveUSBControlPacket()
			if err != nil {
				return false
			}

			usbLineInfo.dwDTERate = byteorder.LEUint32(b[:])
			usbLineInfo.bCharFormat = b[4]
			usbLineInfo.bParityType = b[5]
			usbLineInfo.bDataBits = b[6]
		}

		if setup.BRequest == usb_CDC_SET_CONTROL_LINE_STATE {
			usbLineInfo.lineState = setup.WValueL
		}

		if setup.BRequest == usb_CDC_SET_LINE_CODING || setup.BRequest == usb_CDC_SET_CONTROL_LINE_STATE {
			// auto-reset into the bootloader
			if usbLineInfo.dwDTERate == 1200 && usbLineInfo.lineState&usb_CDC_LINESTATE_DTR == 0 {
				machine.EnterBootloader()
			} else {
				// TODO: cancel any reset
			}
			machine.SendZlp()
		}

		if setup.BRequest == usb_CDC_SEND_BREAK {
			// TODO: something with this value?
			// breakValue = ((uint16_t)setup.wValueH << 8) | setup.wValueL;
			// return false;
			machine.SendZlp()
		}
		return true
	}
	return false
}

// Stop transfers while preserving data in the TX and RX rings.
func stop() {
	if USB == nil {
		return
	}
	state := USB.lockLifecycle()
	USB.running = false
	USB.inflight.Store(0)
	USB.needZLP = false
	USB.rxHeldState.Store(0)
	USB.txActive.Store(0)
	USB.unlockLifecycle(state)
}

// reset resumes the TX pump after the host configures the device again. A bus
// reset drops the packet in flight, so its completion never arrives.
func reset() {
	if USB == nil {
		return
	}
	if machine.USBDev.UsesConfigurationLifecycle() {
		state := USB.lockLifecycle()
		USB.running = true
		USB.startTx()
		USB.unlockLifecycle(state)
		return
	}
	USB.inflight.Store(0)
	USB.needZLP = false
	USB.rxHeldState.Store(0)
	if USB.txActive.Load() != 0 {
		USB.sendFromRing()
	}
}

func EnableUSBCDC() {
	machine.USBCDC = New()
	machine.EnableCDC(USB.txhandler, cdcCallbackRx, cdcSetup)
}

//go:linkname gosched runtime.Gosched
func gosched()
