package msc

import (
	"errors"
	"machine"
	"time"
)

var (
	errWriteOutOfBounds = errors.New("WriteAt offset out of bounds")
)

var _ machine.BlockDevice = (*RecorderDisk)(nil)

// RecorderDisk is a block device that records actions taken on it
type RecorderDisk struct {
	dev  machine.BlockDevice
	log  []RecorderRecord
	last time.Time
	time time.Time
}

type RecorderRecord struct {
	OpCode RecorderOpCode
	Offset int64
	Length int
	Data   []byte
	Time   int64
	valid  bool
}

type RecorderOpCode uint8

const (
	RecorderOpCodeRead RecorderOpCode = iota
	RecorderOpCodeWrite
	RecorderOpCodeEraseBlocks
)

// NewRecorderDisk creates a new RecorderDisk instance
func NewRecorderDisk(dev machine.BlockDevice, count int) *RecorderDisk {
	d := &RecorderDisk{
		dev:  dev,
		log:  make([]RecorderRecord, 0, count),
		last: time.Now(),
	}
	for i := 0; i < count; i++ {
		d.log = append(d.log, RecorderRecord{
			OpCode: RecorderOpCodeRead,
			Offset: 0,
			Length: 0,
			Data:   make([]byte, dev.WriteBlockSize()),
			Time:   0,
		})
	}
	return d
}

func (d *RecorderDisk) Size() int64 {
	return d.dev.Size()
}

func (d *RecorderDisk) WriteBlockSize() int64 {
	return d.dev.WriteBlockSize()
}

func (d *RecorderDisk) EraseBlockSize() int64 {
	return d.dev.EraseBlockSize()
}

func (d *RecorderDisk) EraseBlocks(startBlock, numBlocks int64) error {
	d.Record(RecorderOpCodeEraseBlocks, startBlock, int(numBlocks), []byte{})
	return d.dev.EraseBlocks(startBlock, numBlocks)
}

func (d *RecorderDisk) ReadAt(buffer []byte, offset int64) (int, error) {
	n, err := d.dev.ReadAt(buffer, offset)
	d.Record(RecorderOpCodeRead, offset, n, buffer)
	return n, err
}

func (d *RecorderDisk) WriteAt(buffer []byte, offset int64) (int, error) {
	n, err := d.dev.WriteAt(buffer, offset)
	d.Record(RecorderOpCodeWrite, offset, n, buffer)
	return n, err
}

func (d *RecorderDisk) Record(opCode RecorderOpCode, offset int64, length int, data []byte) {
	n := len(d.log) - 1
	// Shift the log entries up to make room for a new entry
	for i := 0; i < n; i++ {
		d.log[i].OpCode = d.log[i+1].OpCode
		d.log[i].Offset = d.log[i+1].Offset
		d.log[i].Length = d.log[i+1].Length
		d.log[i].Data = d.log[i].Data[:len(d.log[i+1].Data)]
		copy(d.log[i].Data, d.log[i+1].Data)
		d.log[i].Time = d.log[i+1].Time
		d.log[i].valid = d.log[i+1].valid
	}

	// Append the new record
	d.log[n].OpCode = opCode
	d.log[n].Offset = offset
	d.log[n].Length = length
	d.log[n].Data = d.log[n].Data[:len(data)]
	copy(d.log[n].Data, data)
	d.log[n].Time = time.Since(d.time).Microseconds()
	d.time = d.time.Add(time.Since(d.time))
	d.log[n].valid = true
}

func (d *RecorderDisk) ClearLog() {
	for i := range d.log {
		d.log[i].valid = false
	}
	d.time = time.Now()
}

func (d *RecorderDisk) GetLog() []RecorderRecord {
	return d.log
}

func (r *RecorderRecord) String() (string, bool) {
	opCode := "Unknown"
	switch r.OpCode {
	case RecorderOpCodeRead:
		opCode = "Read"
	case RecorderOpCodeWrite:
		opCode = "Write"
	case RecorderOpCodeEraseBlocks:
		opCode = "EraseBlocks"
	}
	b := append([]byte(opCode), ": "...)
	b = appendDecimal(b, r.Offset, 5)
	b = append(b, '+')
	b = appendDecimal(b, int64(r.Length), 2)
	b = append(b, " t:"...)
	b = appendDecimal(b, r.Time, 1)
	b = append(b, " | "...)
	b = appendHex(b, r.Data)
	return string(b), r.valid
}

// appendDecimal appends v in decimal, padded with zeros to width characters.
func appendDecimal(b []byte, v int64, width int) []byte {
	u := uint64(v)
	if v < 0 {
		b = append(b, '-')
		u = -u
		width--
	}
	var buf [20]byte // enough for the digits of a uint64
	i := len(buf)
	for u != 0 || len(buf)-i < width {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	return append(b, buf[i:]...)
}

// appendHex appends the bytes of data in hexadecimal, separated by spaces.
func appendHex(b, data []byte) []byte {
	const digits = "0123456789abcdef"
	for i, c := range data {
		if i != 0 {
			b = append(b, ' ')
		}
		b = append(b, digits[c>>4], digits[c&0xf])
	}
	return b
}
