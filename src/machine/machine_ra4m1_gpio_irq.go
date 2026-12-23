//go:build ra4m1

package machine

import (
	"device/renesas"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// PinChange selects the edge that triggers a pin interrupt.
type PinChange uint8

// IRQCRi.IRQMD values from R01UH0887 section 13.2.1.
const (
	PinFalling PinChange = renesas.ICU_IRQCR_IRQMD_00
	PinRising  PinChange = renesas.ICU_IRQCR_IRQMD_01
	PinToggle  PinChange = renesas.ICU_IRQCR_IRQMD_10
)

const pinIRQSlotBase = 16

var (
	pinIRQPins      [16]Pin
	pinIRQCallbacks [16]func(Pin)
)

// SetInterrupt sets an interrupt to be executed when a particular pin changes
// state. The pin should already be configured as an input, including a pull up
// if no external pull is provided. Calling Configure on the pin later clears
// ISEL and disables the interrupt.
//
// This call will replace a previously set callback on this pin. You can pass a
// nil func to unset the pin change interrupt. If you do so, the change
// parameter is ignored and can be set to any value (such as 0).
func (p Pin) SetInterrupt(change PinChange, callback func(Pin)) error {
	ch, ok := pinIRQChannel(p)
	if !ok {
		return ErrInvalidInputPin
	}

	if pinIRQCallbacks[ch] != nil && pinIRQPins[ch] != p {
		if callback == nil {
			return nil
		}
		return ErrNoPinChangeChannel
	}

	ielsr := &(*[32]volatile.Register32)(unsafe.Pointer(&renesas.ICU.IELSR0))[pinIRQSlotBase+ch]
	irq := pinIRQInterrupt(ch)

	// Unlink IELSRn before changing IRQCRi (R01UH0887 section 13.2.1).
	irq.Disable()
	ielsr.Set(0)

	if callback == nil {
		enableWritingPmnPFS()
		pfsReg(p).ClearBits(renesas.PFS_P000PFS_ISEL_Msk)
		disableWritingPmnPFS()
		pinIRQCallbacks[ch] = nil
		return nil
	}

	// Event numbers for IRQ0 to IRQ15 are 1 + channel (R01UH0887 table 13.4).
	event := uint32(1 + ch)
	unlinkICUEvent(event, event)

	// Setup order from R01UH0887 section 13.4.4.
	irqcr := &(*[16]volatile.Register8)(unsafe.Pointer(&renesas.ICU.IRQCR0))[ch]
	irqcr.Set(0)

	enableWritingPmnPFS()
	pfsReg(p).SetBits(renesas.PFS_P000PFS_ISEL_Msk)
	disableWritingPmnPFS()

	irqcr.Set(uint8(change) & renesas.ICU_IRQCR_IRQMD_Msk)

	pinIRQPins[ch] = p
	pinIRQCallbacks[ch] = callback

	ielsr.Set(event)
	ielsr.ClearBits(renesas.ICU_IELSR_IR_Msk)
	ielsr.Get()
	// Below UART (0x00) and USB (0x40), ARMv7-M ARM B1.5.4.
	irq.SetPriority(0x80)
	irq.Enable()
	return nil
}

// External pin interrupt mapping from R01DS0355 section 1.7, pp. 23 to 26.
// P2_00 is the NMI pin and is intentionally omitted.
func pinIRQChannel(p Pin) (int, bool) {
	switch p {
	case P4_00, P2_06, P1_05:
		return 0, true
	case P2_05, P1_04, P1_01:
		return 1, true
	case P2_13, P1_00, P0_02:
		return 2, true
	case P2_12, P1_10, P0_04:
		return 3, true
	case P4_02, P4_11, P1_11:
		return 4, true
	case P4_01, P4_10, P3_02:
		return 5, true
	case P4_09, P3_01, P0_00:
		return 6, true
	case P4_08, P0_15, P0_01:
		return 7, true
	case P4_15, P3_05:
		return 8, true
	case P4_14, P3_04:
		return 9, true
	case P0_05:
		return 10, true
	case P5_01:
		return 11, true
	case P5_02:
		return 12, true
	case P5_05:
		return 14, true
	case P0_11:
		return 15, true
	default:
		return 0, false
	}
}

func pinIRQInterrupt(ch int) interrupt.Interrupt {
	switch ch {
	case 0:
		return interrupt.New(renesas.IRQ_IEL16, func(interrupt.Interrupt) { handlePinIRQ(0) })
	case 1:
		return interrupt.New(renesas.IRQ_IEL17, func(interrupt.Interrupt) { handlePinIRQ(1) })
	case 2:
		return interrupt.New(renesas.IRQ_IEL18, func(interrupt.Interrupt) { handlePinIRQ(2) })
	case 3:
		return interrupt.New(renesas.IRQ_IEL19, func(interrupt.Interrupt) { handlePinIRQ(3) })
	case 4:
		return interrupt.New(renesas.IRQ_IEL20, func(interrupt.Interrupt) { handlePinIRQ(4) })
	case 5:
		return interrupt.New(renesas.IRQ_IEL21, func(interrupt.Interrupt) { handlePinIRQ(5) })
	case 6:
		return interrupt.New(renesas.IRQ_IEL22, func(interrupt.Interrupt) { handlePinIRQ(6) })
	case 7:
		return interrupt.New(renesas.IRQ_IEL23, func(interrupt.Interrupt) { handlePinIRQ(7) })
	case 8:
		return interrupt.New(renesas.IRQ_IEL24, func(interrupt.Interrupt) { handlePinIRQ(8) })
	case 9:
		return interrupt.New(renesas.IRQ_IEL25, func(interrupt.Interrupt) { handlePinIRQ(9) })
	case 10:
		return interrupt.New(renesas.IRQ_IEL26, func(interrupt.Interrupt) { handlePinIRQ(10) })
	case 11:
		return interrupt.New(renesas.IRQ_IEL27, func(interrupt.Interrupt) { handlePinIRQ(11) })
	case 12:
		return interrupt.New(renesas.IRQ_IEL28, func(interrupt.Interrupt) { handlePinIRQ(12) })
	case 14:
		return interrupt.New(renesas.IRQ_IEL30, func(interrupt.Interrupt) { handlePinIRQ(14) })
	case 15:
		return interrupt.New(renesas.IRQ_IEL31, func(interrupt.Interrupt) { handlePinIRQ(15) })
	default:
		return interrupt.Interrupt{}
	}
}

func handlePinIRQ(ch int) {
	ielsr := &(*[32]volatile.Register32)(unsafe.Pointer(&renesas.ICU.IELSR0))[pinIRQSlotBase+ch]
	ielsr.ClearBits(renesas.ICU_IELSR_IR_Msk)
	ielsr.Get()
	if cb := pinIRQCallbacks[ch]; cb != nil {
		cb(pinIRQPins[ch])
	}
}
