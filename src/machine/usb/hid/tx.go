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
	packet     [txPacketBufferSize]byte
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
	if len(b) == 0 || len(b) > usb.EndpointPacketSize {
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
		if attempt == txAttempts-1 {
			for !q.fits(len(b)) && q.dropOutdated(b[0]) {
			}
		}
		queued := q.fits(len(b))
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

// fits returns whether there is space for a report of n bytes.
func (q *txQueue) fits(n int) bool {
	return int(q.used)+1+n <= len(q.buf)
}

// dropOutdated drops the oldest queued report that has a later one with the same
// ID, counting a new report with ID next. The host still gets the last state.
func (q *txQueue) dropOutdated(next byte) bool {
	for i := uint16(0); i < q.used; i += q.size(i) {
		if q.outdated(i, next) {
			// Move the earlier reports over the dropped one.
			n := q.size(i)
			for ; i > 0; i-- {
				*q.at(i - 1 + n) = *q.at(i - 1)
			}
			q.head = (q.head + n) % txBufferSize
			q.used -= n
			return true
		}
	}
	return false
}

// outdated returns whether a later report has the same ID as the one at i.
func (q *txQueue) outdated(i uint16, next byte) bool {
	id := *q.at(i + 1)
	for j := i + q.size(i); j < q.used; j += q.size(j) {
		if *q.at(j + 1) == id {
			return true
		}
	}
	return next == id
}

// at returns the byte stored i bytes after the head.
func (q *txQueue) at(i uint16) *byte {
	return &q.buf[(q.head+i)%txBufferSize]
}

// size returns the size of the queued report at i, with its length byte.
func (q *txQueue) size(i uint16) uint16 {
	return 1 + uint16(*q.at(i))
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
	var accepted bool
	if txPacketBufferSize == 0 {
		accepted = q.sendInPlace(n)
	} else {
		for i := 0; i < n; i++ {
			q.packet[i] = q.buf[(int(q.head)+1+i)%len(q.buf)]
		}
		accepted = machine.SendUSBInPacket(hidEndpoint, q.packet[:n])
	}
	if accepted {
		q.head = uint16((int(q.head) + 1 + n) % len(q.buf))
		q.used -= uint16(1 + n)
		q.active = true
	}
}

// AVR copies the packet into the FIFO before returning, so it can borrow q.buf.
// Restore the ring before committing the dequeue or retaining the rejected head.
func (q *txQueue) sendInPlace(n int) bool {
	start := (int(q.head) + 1) % len(q.buf)
	if start+n <= len(q.buf) {
		return machine.SendUSBInPacket(hidEndpoint, q.buf[start:start+n])
	}
	rotateTXBuffer(q.buf[:], start)
	accepted := machine.SendUSBInPacket(hidEndpoint, q.buf[:n])
	rotateTXBuffer(q.buf[:], len(q.buf)-start)
	return accepted
}

func rotateTXBuffer(buf []byte, start int) {
	reverseTXBytes(buf[:start])
	reverseTXBytes(buf[start:])
	reverseTXBytes(buf)
}

func reverseTXBytes(buf []byte) {
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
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
// On AVR it retries a full queue a limited number of times. If the queue is
// still full, it drops a queued report that has a later one with the same ID.
// A configuration change or an invalid length drops the new report.
func SendReport(b []byte) {
	tx.send(b)
}
