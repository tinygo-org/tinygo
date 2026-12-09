package machine

import (
	"runtime/volatile"
)

// RingBuffer is ring buffer implementation inspired by post at
// https://www.embeddedrelated.com/showthread/comp.arch.embedded/77084-1.php
//
// Put and Get are safe for one writer and one reader on a single core,
// such as an interrupt handler and the main loop.
type RingBuffer struct {
	rxbuffer [bufferSize]volatile.Register8
	head     volatile.Register8
	tail     volatile.Register8
}

// NewRingBuffer returns a new ring buffer.
func NewRingBuffer() *RingBuffer {
	return &RingBuffer{}
}

// Used returns how many bytes in buffer have been used.
func (rb *RingBuffer) Used() uint8 {
	return uint8(rb.head.Get() - rb.tail.Get())
}

// Put stores a byte in the buffer. If the buffer is already
// full, the method will return false.
func (rb *RingBuffer) Put(val byte) bool {
	if rb.Used() != bufferSize {
		head := rb.head.Get() + 1
		rb.rxbuffer[head%bufferSize].Set(val)
		rb.head.Set(head)
		return true
	}
	return false
}

// Get returns a byte from the buffer. If the buffer is empty,
// the method will return a false as the second value.
func (rb *RingBuffer) Get() (byte, bool) {
	if rb.Used() != 0 {
		tail := rb.tail.Get() + 1
		val := rb.rxbuffer[tail%bufferSize].Get()
		rb.tail.Set(tail)
		return val, true
	}
	return 0, false
}

// Clear discards all bytes in the buffer.
func (rb *RingBuffer) Clear() {
	rb.tail.Set(rb.head.Get())
}
