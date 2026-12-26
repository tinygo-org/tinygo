//go:build bcm2711 || bcm2835 || bcm2836 || bcm2837

// Package bcm gives access to the VideoCore mailbox of the BCM2711, BCM2835, BCM2836 and BCM2837.
package bcm

import (
	"device/arm"
	"errors"
	"internal/task"
	"runtime/volatile"
	"unsafe"
)

// Mailbox is the ARM to VideoCore mailbox. ARM reads mailbox 0 and writes
// mailbox 1.
// https://github.com/raspberrypi/firmware/wiki/Mailboxes
type Mailbox struct {
	Read    volatile.Register32 // 0x00
	_       [5]uint32
	Status0 volatile.Register32 // 0x18
	Config0 volatile.Register32 // 0x1c
	Write   volatile.Register32 // 0x20
	_       [5]uint32
	Status1 volatile.Register32 // 0x38
	Config1 volatile.Register32 // 0x3c
}

const (
	MailboxFull  = 1 << 31
	MailboxEmpty = 1 << 30

	ChannelProperty = 8

	propertyRequest = 0
	propertySuccess = 0x80000000
)

var Mailbox0 = (*Mailbox)(unsafe.Pointer(uintptr(PeripheralBase + 0xb880)))

var (
	errChannel  = errors.New("mailbox: response on another channel")
	errResponse = errors.New("mailbox: request failed")
	errSize     = errors.New("mailbox: message too large")
)

// Call sends data, a 16-byte aligned bus address, to a channel and returns the
// data of the reply. Only one core can use it at a time.
func (m *Mailbox) Call(channel, data uint32) (uint32, error) {
	for m.Status0.Get()&MailboxEmpty == 0 {
		m.Read.Get()
	}
	for m.Status1.Get()&MailboxFull != 0 {
	}
	m.Write.Set(data&^0xf | channel&0xf)
	for m.Status0.Get()&MailboxEmpty != 0 {
	}
	reply := m.Read.Get()
	if reply&0xf != channel&0xf {
		return 0, errChannel
	}
	return reply &^ 0xf, nil
}

// The property buffer must be 16-byte aligned. Cache line alignment keeps cache
// maintenance away from other data.
var propertyBuf [256 + cacheLine/4]uint32

// Protects propertyBuf and the order of the replies between cores.
var propertyLock task.PMutex

// Property sends a property message on the property channel. buf holds the
// whole message, starting with the size word, and gets the response.
// https://github.com/raspberrypi/firmware/wiki/Mailbox-property-interface
func (m *Mailbox) Property(buf []uint32) error {
	if len(buf) > 256 {
		return errSize
	}
	propertyLock.Lock()
	err := m.property(buf)
	propertyLock.Unlock()
	return err
}

func (m *Mailbox) property(buf []uint32) error {
	off := (cacheLine - uintptr(unsafe.Pointer(&propertyBuf[0]))%cacheLine) % cacheLine / 4
	msg := propertyBuf[off : off+256]
	copy(msg, buf)
	msg[0] = uint32(len(buf) * 4)
	msg[1] = propertyRequest
	start := uintptr(unsafe.Pointer(&msg[0]))
	end := start + uintptr(len(buf)*4)
	arm.CleanDCache(start, end-start)
	reply, err := m.Call(ChannelProperty, uint32(start)|busAlias)
	arm.InvalidateDCache(start, end-start)
	if err != nil {
		return err
	}
	if reply != (uint32(start)|busAlias)&^0xf {
		return errChannel
	}
	copy(buf, msg[:len(buf)])
	if buf[1] != propertySuccess {
		return errResponse
	}
	return nil
}
