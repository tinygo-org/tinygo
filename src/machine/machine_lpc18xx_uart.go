//go:build lpc18xx

package machine

import (
	"device/nxp"
	"runtime/interrupt"
	"runtime/volatile"
)

// The UART base clocks run from the 12 MHz IRC.
const uartClock = 12 * MHz

// UART is one of the USART0, USART2 or USART3 peripherals.
type UART struct {
	Buffer    *RingBuffer
	Bus       *nxp.USART_Type
	Interrupt interrupt.Interrupt

	baseClock   *volatile.Register32
	branchClock *volatile.Register32
	busClock    *volatile.Register32
	tx, rx      pinPad
}

// Configure the UART. The TX and RX pads are fixed by the board.
func (uart *UART) Configure(config UARTConfig) error {
	if config.BaudRate == 0 {
		config.BaudRate = 115200
	}

	uart.baseClock.Set(nxp.CGU_BASE_UART0_CLK_CLK_SEL_IRC_DEFAULT<<nxp.CGU_BASE_UART0_CLK_CLK_SEL_Pos | nxp.CGU_BASE_UART0_CLK_AUTOBLOCK)
	uart.branchClock.SetBits(nxp.CCU1_CLK_M3_USART0_CFG_RUN)
	uart.busClock.SetBits(nxp.CCU2_CLK_APB2_USART3_CFG_RUN)

	uart.tx.sfs().Set(uint32(uart.tx.fn) | scuEPUN)
	uart.rx.sfs().Set(uint32(uart.rx.fn) | scuEZI)

	// IIR is FCR when written.
	uart.Bus.IIR.Set(nxp.USART_FCR_FIFOEN | nxp.USART_FCR_RXFIFORES | nxp.USART_FCR_TXFIFORES)
	uart.SetBaudRate(config.BaudRate)
	uart.Bus.TER.Set(nxp.USART_TER_TXEN)

	// DLM is IER when DLAB is clear.
	uart.Bus.DLM.Set(nxp.USART_IER_RBRIE)
	uart.Interrupt.Enable()
	return nil
}

// SetBaudRate sets the UART baud rate.
// The rate is PCLK / (16 * DL * (1 + DIVADDVAL / MULVAL)), see UM10430 USART0_2_3 baud rate calculation.
func (uart *UART) SetBaudRate(br uint32) {
	bestDL, bestDiv, bestMul := uint32(0), uint32(0), uint32(1)
	bestErr := ^uint32(0)
	for mul := uint32(1); mul <= 15; mul++ {
		for div := uint32(0); div < mul; div++ {
			d := 16 * br * (mul + div)
			dl := (uartClock*mul + d/2) / d
			if dl == 0 || dl > 0xffff || (div > 0 && dl < 3) {
				continue
			}
			actual := uartClock * mul / (16 * dl * (mul + div))
			e := actual - br
			if actual < br {
				e = br - actual
			}
			if e < bestErr {
				bestDL, bestDiv, bestMul, bestErr = dl, div, mul, e
			}
		}
	}

	// RBR is DLL and DLM is the divisor high byte when DLAB is set.
	uart.Bus.LCR.Set(nxp.USART_LCR_DLAB | nxp.USART_LCR_WLS_8_BIT_CHARACTER_LENG)
	uart.Bus.RBR.Set(bestDL & 0xff)
	uart.Bus.DLM.Set(bestDL >> 8)
	uart.Bus.FDR.Set(bestDiv<<nxp.USART_FDR_DIVADDVAL_Pos | bestMul<<nxp.USART_FDR_MULVAL_Pos)
	uart.Bus.LCR.Set(nxp.USART_LCR_WLS_8_BIT_CHARACTER_LENG)
}

func (uart *UART) writeByte(c byte) error {
	for !uart.Bus.LSR.HasBits(nxp.USART_LSR_THRE) {
	}
	// RBR is THR when written.
	uart.Bus.RBR.Set(uint32(c))
	return nil
}

func (uart *UART) flush() {
	for !uart.Bus.LSR.HasBits(nxp.USART_LSR_TEMT) {
	}
}

func (uart *UART) handleInterrupt(interrupt.Interrupt) {
	uart.Bus.IIR.Get()
	for uart.Bus.LSR.HasBits(nxp.USART_LSR_RDR) {
		uart.Receive(byte(uart.Bus.RBR.Get()))
	}
}
