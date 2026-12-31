package hid

import (
	"machine"
	"machine/usb"
	"runtime/interrupt"
	"sync/atomic"
)

// txBufferSize holds bufferSize keyboard reports, each with its length byte.
const txBufferSize = bufferSize * (9 + 1)

// txQueue serializes reports from devices sharing the HID IN endpoint.
type txQueue struct {
	locked     atomic.Uint32
	configured bool // the configuration lifecycle has started the endpoint
	active     bool // a report is in flight
	generation txGeneration
	head       uint16
	used       uint16
	buf        [txBufferSize]byte // reports, each preceded by its length
	packet     [usb.EndpointPacketSize]byte
}

var tx txQueue

// lock protects the queue against concurrent access from USB interrupts
// and other cores.
func (q *txQueue) lock() interrupt.State {
	for {
		state := interrupt.Disable()
		if q.locked.CompareAndSwap(0, 1) {
			return state
		}
		interrupt.Restore(state)
	}
}

func (q *txQueue) unlock(state interrupt.State) {
	q.locked.Store(0)
	interrupt.Restore(state)
}

// send transmits b, or queues it while another report is in flight.
func (q *txQueue) send(b []byte) {
	if len(b) == 0 || len(b) > len(q.packet) {
		return
	}
	var generation uint32
	for attempt := uint32(0); attempt < txAttempts; attempt++ {
		state := q.lock()
		if attempt == 0 {
			generation = q.generation.get()
		}
		// Some ports clear InitEndpointComplete without calling the stop handler.
		if !q.configured || !machine.USBDev.InitEndpointComplete || q.generation.get() != generation {
			q.unlock(state)
			return
		}
		hadQueued := q.used != 0
		if !q.active && !hadQueued {
			q.active = machine.SendUSBInPacket(hidEndpoint, b)
			if q.active {
				q.unlock(state)
				return
			}
		}
		queued := int(q.used)+1+len(b) <= len(q.buf)
		if queued {
			q.put(byte(len(b)))
			for _, c := range b {
				q.put(c)
			}
		}
		if !q.active && hadQueued {
			q.sendNext()
		}
		q.unlock(state)
		if queued {
			return
		}
	}
}

func (q *txQueue) put(c byte) {
	q.buf[(q.head+q.used)%txBufferSize] = c
	q.used++
}

// sendNext keeps the head queued until the controller accepts the packet.
func (q *txQueue) sendNext() {
	if q.used == 0 {
		return
	}
	n := int(q.buf[q.head])
	for i := 0; i < n; i++ {
		q.packet[i] = q.buf[(int(q.head)+1+i)%len(q.buf)]
	}
	if machine.SendUSBInPacket(hidEndpoint, q.packet[:n]) {
		q.head = uint16((int(q.head) + 1 + n) % len(q.buf))
		q.used -= uint16(1 + n)
		q.active = true
	}
}

// complete handles the end of a transfer and sends the next queued report.
// A rejected report stays queued. It returns whether a report is in flight.
func (q *txQueue) complete() bool {
	state := q.lock()
	// Ignore completions when the queue is stopped or has no active transfer.
	if q.configured && q.active {
		q.active = false
		q.sendNext()
	}
	active := q.active
	q.unlock(state)
	return active
}

// reset forgets the report in flight, whose completion may never arrive, and
// drops the queued ones.
func (q *txQueue) reset(configured bool) {
	state := q.lock()
	q.generation.advance()
	q.configured = configured
	q.active = false
	q.head = 0
	q.used = 0
	q.unlock(state)
}

// discard drops queued reports without changing the accepted in-flight packet.
func (q *txQueue) discard() {
	state := q.lock()
	q.head = 0
	q.used = 0
	q.unlock(state)
}

// StopTx discards queued reports on the shared HID IN endpoint.
// A packet already accepted by the controller remains in flight.
func StopTx() { tx.discard() }

// SendReport sends a HID report, or queues it while another one is in flight.
// On AVR it retries a full queue a limited number of times. A configuration
// change, invalid length, or unavailable queue space drops the report.
func SendReport(b []byte) {
	tx.send(b)
}
