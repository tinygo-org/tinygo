//go:build esp32c3 || esp32c5 || esp32c6 || esp32h2 || esp32p4 || esp32s3

package machine

import (
	"device/esp"
	"errors"
	"runtime/interrupt"
)

type UART struct {
	Bus                  *esp.UART_Type
	Buffer               *RingBuffer
	ParityErrorDetected  bool // set when parity error detected
	DataErrorDetected    bool // set when data corruption detected
	DataOverflowDetected bool // set when data overflow detected in UART FIFO buffer or RingBuffer
	txPending            bool // data written since the last flush
	interrupt            interrupt.Interrupt
}

const (
	defaultDataBits = 8
	defaultStopBit  = 1
	defaultParity   = ParityNone

	uartInterrupts = esp.UART_INT_ENA_RXFIFO_FULL |
		esp.UART_INT_ENA_PARITY_ERR |
		esp.UART_INT_ENA_FRM_ERR |
		esp.UART_INT_ENA_RXFIFO_OVF |
		esp.UART_INT_ENA_GLITCH_DET

	uart_empty_thresh_default = 10

	// RX_SCLK_EN is the bit after TX_SCLK_EN on each chip. The H2 SVD names it SCLK_EN.
	// See ESP-IDF soc/esp32h2/register/soc/uart_struct.h uart_clk_conf_reg_t.
	uartCoreClocks = esp.UART_CLK_CONF_TX_SCLK_EN | esp.UART_CLK_CONF_TX_SCLK_EN<<1
)

func init() {
	UART0.interrupt = interrupt.New(cpuInterruptFromUART0, _UART0.serveInterrupt)
	UART1.interrupt = interrupt.New(cpuInterruptFromUART1, _UART1.serveInterrupt)
}

var (
	DefaultUART = UART0

	UART0  = &_UART0
	_UART0 = UART{Bus: esp.UART0, Buffer: NewRingBuffer()}
	UART1  = &_UART1
	_UART1 = UART{Bus: esp.UART1, Buffer: NewRingBuffer()}

	errSamePins         = errors.New("UART: invalid pin combination")
	errWrongUART        = errors.New("UART: unsupported UARTn")
	errWrongBitSize     = errors.New("UART: invalid data size")
	errWrongStopBitSize = errors.New("UART: invalid bit size")
)

func (uart *UART) Configure(config UARTConfig) error {
	if config.BaudRate == 0 {
		config.BaudRate = 115200
	}
	if uart.Bus == esp.UART0 && config.TX == 0 && config.RX == 0 {
		config.TX = UART0_TX_PIN
		config.RX = UART0_RX_PIN
	}
	if config.TX == config.RX {
		return errSamePins
	}
	bus := busFor(uart.Bus)
	if bus.interruptMapReg == nil {
		return errWrongUART
	}
	if err := validateFormat(defaultDataBits, defaultStopBit); err != nil {
		return err
	}
	initUARTClock(uart.Bus, bus)
	uart.txPending = false

	uart.Bus.CLK_CONF.ClearBits(uartCoreClocks)
	uart.setBaudRate(config.BaudRate)
	uart.setFormat(defaultDataBits, defaultStopBit, defaultParity)
	uart.Bus.SetRS485_CONF_RS485_EN(0)
	uart.Bus.SetRS485_CONF_RS485TX_RX_EN(0)
	uart.Bus.SetRS485_CONF_RS485RXBY_TX_EN(0)
	uart.Bus.SetCONF0_IRDA_EN(0)
	uart.Bus.SetCONF0_TX_FLOW_EN(0)
	uartDisableRXFlow(uart.Bus)
	uart.setupPins(config, bus)
	uart.configureInterrupt(bus)
	uart.enableTransmitter()
	uart.enableReceiver()
	uart.Bus.CLK_CONF.SetBits(uartCoreClocks)
	uartSync(uart.Bus)
	return nil
}

// SetBaudRate sets the baud rate and syncs it, as CLKDIV only takes effect after
// REG_UPDATE on the C5, C6, H2 and P4 (ESP32-C6 TRM v1.2, section 27.5.1).
func (uart *UART) SetBaudRate(baudRate uint32) {
	uart.setBaudRate(baudRate)
	uartSync(uart.Bus)
}

func (uart *UART) SetFormat(dataBits, stopBits int, parity UARTParity) error {
	if err := validateFormat(dataBits, stopBits); err != nil {
		return err
	}
	uart.setFormat(dataBits, stopBits, parity)
	uartSync(uart.Bus)
	return nil
}

func validateFormat(dataBits, stopBits int) error {
	if dataBits < 5 || dataBits > 8 {
		return errWrongBitSize
	}
	if stopBits > 1 {
		return errWrongStopBitSize
	}
	return nil
}

func (uart *UART) setFormat(dataBits, stopBits int, parity UARTParity) {
	uart.Bus.SetCONF0_BIT_NUM(uint32(dataBits - 5))
	uart.Bus.SetCONF0_STOP_BIT_NUM(uint32(stopBits))
	switch parity {
	case ParityNone:
		uart.Bus.SetCONF0_PARITY_EN(0)
	case ParityEven:
		uart.Bus.SetCONF0_PARITY_EN(1)
		uart.Bus.SetCONF0_PARITY(0)
	case ParityOdd:
		uart.Bus.SetCONF0_PARITY_EN(1)
		uart.Bus.SetCONF0_PARITY(1)
	}
}

func (uart *UART) setupPins(config UARTConfig, regs registerSet) {
	config.RX.Configure(PinConfig{Mode: PinInputPullup})
	if config.TX != NoPin {
		config.TX.Configure(PinConfig{Mode: PinInputPullup})
		uartEnableTX(config.TX)

		// link TX with GPIO signal X (technical reference manual, GPIO matrix)
		if config.InvertTX {
			config.TX.outFunc().Set(regs.gpioMatrixSignal | esp.GPIO_FUNC_OUT_SEL_CFG_INV_SEL)
		} else {
			config.TX.outFunc().Set(regs.gpioMatrixSignal)
		}
	}
	// link RX with GPIO signal X and route signals via GPIO matrix
	if config.RX != NoPin {
		if config.InvertRX {
			inFunc(regs.gpioMatrixSignal).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | uint32(config.RX) | esp.GPIO_FUNC_IN_SEL_CFG_IN_INV_SEL)
		} else {
			inFunc(regs.gpioMatrixSignal).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | uint32(config.RX))
		}
	}
}

func (uart *UART) configureInterrupt(regs registerSet) {
	// Disable all UART interrupts
	uart.Bus.INT_ENA.ClearBits(0x0ffff)

	regs.interruptMapReg.Set(regs.cpuInterrupt)
	uart.interrupt.Enable()
}

func (uart *UART) enableTransmitter() {
	uart.Bus.SetCONF0_TXFIFO_RST(1)
	uart.Bus.SetCONF0_TXFIFO_RST(0)
	uart.Bus.SetCONF1_TXFIFO_EMPTY_THRHD(uart_empty_thresh_default)
}

func (uart *UART) enableReceiver() {
	uart.Bus.SetCONF0_RXFIFO_RST(1)
	uart.Bus.SetCONF0_RXFIFO_RST(0)
	uart.Bus.SetCONF1_RXFIFO_FULL_THRHD(1)
	uart.Bus.SetINT_ENA_RXFIFO_FULL(1)
	uart.Bus.SetINT_ENA_FRM_ERR(1)
	uart.Bus.SetINT_ENA_PARITY_ERR(1)
	uart.Bus.SetINT_ENA_GLITCH_DET(1)
	uart.Bus.SetINT_ENA_RXFIFO_OVF(1)
}

func (uart *UART) serveInterrupt(interrupt.Interrupt) {
	// get interrupt status
	interruptFlag := uart.Bus.INT_ST.Get()
	if (interruptFlag & uartInterrupts) == 0 {
		return
	}

	// block UART interrupts while processing
	uart.Bus.INT_ENA.ClearBits(uartInterrupts)

	if interruptFlag&esp.UART_INT_ENA_RXFIFO_FULL > 0 {
		for uart.Bus.GetSTATUS_RXFIFO_CNT() > 0 {
			b := uart.Bus.GetFIFO_RXFIFO_RD_BYTE()
			if !uart.Buffer.Put(byte(b & 0xff)) {
				uart.DataOverflowDetected = true
			}
		}
	}
	if interruptFlag&esp.UART_INT_ENA_PARITY_ERR > 0 {
		uart.ParityErrorDetected = true
	}
	if 0 != interruptFlag&esp.UART_INT_ENA_FRM_ERR {
		uart.DataErrorDetected = true
	}
	if 0 != interruptFlag&esp.UART_INT_ENA_RXFIFO_OVF {
		uart.DataOverflowDetected = true
	}
	if 0 != interruptFlag&esp.UART_INT_ENA_GLITCH_DET {
		uart.DataErrorDetected = true
	}

	// Clear the UART interrupt status
	uart.Bus.INT_CLR.SetBits(interruptFlag)
	uart.Bus.INT_CLR.ClearBits(interruptFlag)
	// Enable interrupts
	uart.Bus.INT_ENA.Set(uartInterrupts)
}

func (uart *UART) writeByte(b byte) error {
	for (uart.Bus.STATUS.Get()&esp.UART_STATUS_TXFIFO_CNT_Msk)>>esp.UART_STATUS_TXFIFO_CNT_Pos >= 128 {
		// Wait until there is space in the transmit buffer.
	}
	// Clear TX_DONE before the write, clearing it after could lose the TX_DONE of this byte.
	mask := interrupt.Disable()
	uart.Bus.INT_CLR.Set(esp.UART_INT_CLR_TX_DONE)
	uart.Bus.FIFO.Set(uint32(b))
	uart.txPending = true
	interrupt.Restore(mask)
	return nil
}

func (uart *UART) flush() {
	if !uart.txPending {
		return
	}
	// Idle alone reads true briefly after a byte leaves the FIFO, so wait for TX_DONE first.
	// The FSM status lags TX_DONE (ESP-IDF v5.4.1 uart.c, uart_wait_tx_done).
	for uart.Bus.GetINT_RAW_TX_DONE() == 0 {
	}
	for uart.Bus.GetSTATUS_TXFIFO_CNT() != 0 || uart.Bus.GetFSM_STATUS_ST_UTX_OUT() != 0 {
	}
	uart.txPending = false
}

// uartDividers gives the baud rate divider, in 1/16 steps, and the source clock
// divider for baudRate. See ESP-IDF hal/esp32c3/include/hal/uart_ll.h uart_ll_set_baudrate.
func uartDividers(baudRate uint32) (clkDiv, sclkDiv uint32) {
	const maxDiv = 1<<12 - 1
	if baudRate == 0 {
		baudRate = 115200
	}
	baud := uint64(baudRate)
	sclk := (uartClockFreq + maxDiv*baud - 1) / (maxDiv * baud)
	clk := (uartClockFreq << 4) / (baud * sclk)
	return uint32(clk), uint32(sclk)
}
