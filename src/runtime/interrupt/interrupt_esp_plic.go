//go:build esp32c6 || esp32h2

package interrupt

import (
	"device/esp"
	"device/riscv"
	"errors"
	_ "unsafe"
)

// numCores counts the HP core only. Go code does not run on the LP core.
const numCores = 1

// Enable registers a CPU interrupt.
// The ESP32-C6 and ESP32-H2 have 31 CPU independent interrupts (1..31).
func (i Interrupt) Enable() error {
	if i.num < 1 || i.num > 31 {
		return errors.New("interrupt must be in range of 1 through 31")
	}
	mask := riscv.DisableInterrupts()

	// Enable CPU interrupt number i.num via the PLIC.
	esp.PLIC_MX.MXINT_ENABLE.SetBits(1 << i.num)

	// Set pulse interrupt type (rising edge detection).
	esp.PLIC_MX.MXINT_TYPE.SetBits(1 << i.num)

	// Set default priority (must be >= threshold to be delivered).
	esp.PLIC_MX.MXINT_PRI[i.num].Set(defaultThreshold)

	// Reset interrupt before re-enabling.
	esp.PLIC_MX.MXINT_CLEAR.SetBits(1 << i.num)
	esp.PLIC_MX.MXINT_CLEAR.ClearBits(1 << i.num)

	riscv.Fence()
	riscv.EnableInterrupts(mask)
	return nil
}

// Adding pseudo function calls that is replaced by the compiler with the actual
// functions registered through interrupt.New.
//
//go:linkname callHandlers runtime/interrupt.callHandlers
func callHandlers(num int)

//go:linkname signalInterrupt runtime.signalInterrupt
func signalInterrupt()

const (
	IRQNUM_1 = 1 + iota
	IRQNUM_2
	IRQNUM_3
	IRQNUM_4
	IRQNUM_5
	IRQNUM_6
	IRQNUM_7
	IRQNUM_8
	IRQNUM_9
	IRQNUM_10
	IRQNUM_11
	IRQNUM_12
	IRQNUM_13
	IRQNUM_14
	IRQNUM_15
	IRQNUM_16
	IRQNUM_17
	IRQNUM_18
	IRQNUM_19
	IRQNUM_20
	IRQNUM_21
	IRQNUM_22
	IRQNUM_23
	IRQNUM_24
	IRQNUM_25
	IRQNUM_26
	IRQNUM_27
	IRQNUM_28
	IRQNUM_29
	IRQNUM_30
	IRQNUM_31
)

const (
	defaultThreshold = 5
	// Priority 0 disables an interrupt on ESP32-C6 and ESP32-H2.
	disableThreshold = 0
)

func callHandler(n int) {
	switch n {
	case IRQNUM_1:
		callHandlers(IRQNUM_1)
	case IRQNUM_2:
		callHandlers(IRQNUM_2)
	case IRQNUM_3:
		callHandlers(IRQNUM_3)
	case IRQNUM_4:
		callHandlers(IRQNUM_4)
	case IRQNUM_5:
		callHandlers(IRQNUM_5)
	case IRQNUM_6:
		callHandlers(IRQNUM_6)
	case IRQNUM_7:
		callHandlers(IRQNUM_7)
	case IRQNUM_8:
		callHandlers(IRQNUM_8)
	case IRQNUM_9:
		callHandlers(IRQNUM_9)
	case IRQNUM_10:
		callHandlers(IRQNUM_10)
	case IRQNUM_11:
		callHandlers(IRQNUM_11)
	case IRQNUM_12:
		callHandlers(IRQNUM_12)
	case IRQNUM_13:
		callHandlers(IRQNUM_13)
	case IRQNUM_14:
		callHandlers(IRQNUM_14)
	case IRQNUM_15:
		callHandlers(IRQNUM_15)
	case IRQNUM_16:
		callHandlers(IRQNUM_16)
	case IRQNUM_17:
		callHandlers(IRQNUM_17)
	case IRQNUM_18:
		callHandlers(IRQNUM_18)
	case IRQNUM_19:
		callHandlers(IRQNUM_19)
	case IRQNUM_20:
		callHandlers(IRQNUM_20)
	case IRQNUM_21:
		callHandlers(IRQNUM_21)
	case IRQNUM_22:
		callHandlers(IRQNUM_22)
	case IRQNUM_23:
		callHandlers(IRQNUM_23)
	case IRQNUM_24:
		callHandlers(IRQNUM_24)
	case IRQNUM_25:
		callHandlers(IRQNUM_25)
	case IRQNUM_26:
		callHandlers(IRQNUM_26)
	case IRQNUM_27:
		callHandlers(IRQNUM_27)
	case IRQNUM_28:
		callHandlers(IRQNUM_28)
	case IRQNUM_29:
		callHandlers(IRQNUM_29)
	case IRQNUM_30:
		callHandlers(IRQNUM_30)
	case IRQNUM_31:
		callHandlers(IRQNUM_31)
	}
}

//export handleInterrupt
func handleInterrupt() {
	mcause := riscv.MCAUSE.Get()
	exception := mcause&(1<<31) == 0
	interruptNumber := uint32(mcause & 0x1f)

	if !exception && interruptNumber > 0 {
		// Save MSTATUS & MEPC, which could be overwritten by another CPU interrupt.
		mstatus := riscv.MSTATUS.Get()
		mepc := riscv.MEPC.Get()
		// Temporarily disable this interrupt by lowering its PLIC priority
		// below the threshold.
		thresholdSave := esp.PLIC_MX.MXINT_PRI[interruptNumber].Get()
		esp.PLIC_MX.MXINT_PRI[interruptNumber].Set(disableThreshold)
		riscv.Fence()

		interruptBit := uint32(1 << interruptNumber)

		// Reset pending status interrupt.
		if esp.PLIC_MX.MXINT_TYPE.Get()&interruptBit != 0 {
			// Edge type interrupt.
			esp.PLIC_MX.MXINT_CLEAR.SetBits(interruptBit)
			esp.PLIC_MX.MXINT_CLEAR.ClearBits(interruptBit)
		} else {
			// Level type interrupt.
			esp.PLIC_MX.MXINT_CLEAR.ClearBits(interruptBit)
		}

		// Enable CPU interrupts.
		riscv.MSTATUS.SetBits(riscv.MSTATUS_MIE)

		// Call registered interrupt handler(s).
		callHandler(int(interruptNumber))

		// Signal to sleepTicks that an interrupt has occurred.
		signalInterrupt()

		// Disable CPU interrupts.
		riscv.MSTATUS.ClearBits(riscv.MSTATUS_MIE)

		// Restore interrupt priority to enable interrupt again.
		esp.PLIC_MX.MXINT_PRI[interruptNumber].Set(thresholdSave)
		riscv.Fence()

		// Zero MCAUSE so that interrupt.In() returns false once we
		// return to normal (non-interrupt) code.
		riscv.MCAUSE.Set(0)

		// Restore MSTATUS & MEPC.
		riscv.MSTATUS.Set(mstatus)
		riscv.MEPC.Set(mepc)
	} else {
		handleException(mcause)
	}
}
