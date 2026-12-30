//go:build m68k && qemu

package machine

import "errors"

const deviceName = "m68k-qemu"

const pollIn = 1

// pollfd is struct pollfd of Linux, see include/uapi/asm-generic/poll.h.
type pollfd struct {
	fd      int32
	events  int16
	revents int16
}

//go:noescape
//export tinygo_m68k_read
func m68kRead(fd int32, buf *byte, count uintptr) int32

//go:noescape
//export tinygo_m68k_write
func m68kWrite(fd int32, buf *byte, count uintptr) int32

//go:noescape
//export tinygo_m68k_poll
func m68kPoll(fds *pollfd, nfds uintptr, timeout int32) int32

//go:noescape
//export tinygo_m68k_getrandom
func m68kGetrandom(buf *uint32, count uintptr, flags uint32) int32

func (p Pin) Set(high bool) {
	// no pins defined
}

var errNoRNG = errors.New("machine: no entropy source found")

// GetRNG returns a random number from the emulator.
func GetRNG() (uint32, error) {
	var n uint32
	if m68kGetrandom(&n, 4, 0) != 4 {
		return 0, errNoRNG
	}
	return n, nil
}

// UART is the standard input and output of the emulator.
type UART struct {
	input    byte
	hasInput bool
}

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      UART
)

func (uart *UART) Configure(config UARTConfig) error {
	return nil
}

func (uart *UART) WriteByte(c byte) error {
	m68kWrite(1, &c, 1)
	return nil
}

func (uart *UART) Write(data []byte) (n int, err error) {
	for _, c := range data {
		uart.WriteByte(c)
	}
	return len(data), nil
}

// Buffered returns 1 if there is a byte to read. It does not wait for input.
func (uart *UART) Buffered() int {
	if !uart.hasInput {
		fd := pollfd{fd: 0, events: pollIn}
		if m68kPoll(&fd, 1, 0) != 1 {
			return 0
		}
		// The input is also ready at the end of the file, where n is 0.
		n := m68kRead(0, &uart.input, 1)
		uart.hasInput = n == 1
	}
	if uart.hasInput {
		return 1
	}
	return 0
}

func (uart *UART) ReadByte() (byte, error) {
	if uart.Buffered() == 0 {
		return 0, errNoByte
	}
	uart.hasInput = false
	return uart.input, nil
}
