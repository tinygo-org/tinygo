//go:build rp2040

package machine

import "device/rp2"

// SetIRQ enables or disables this PWM slice's wrap interrupt.
func (pwm pwmGroup) SetIRQ(enabled bool) {
	mask := uint32(1) << pwm.peripheral()
	if enabled {
		rp2.AtomicSet(&rp2.PWM.IRQ_CTRL[0].INTE, mask)
	} else {
		rp2.AtomicClear(&rp2.PWM.IRQ_CTRL[0].INTE, mask)
	}
}

// ClearIRQ clears this PWM slice's pending wrap and forced interrupts.
func (pwm pwmGroup) ClearIRQ() {
	mask := uint32(1) << pwm.peripheral()
	rp2.AtomicClear(&rp2.PWM.IRQ_CTRL[0].INTF, mask)
	rp2.PWM.INTR.Set(mask)
}

// ForceIRQ forces an interrupt request for this PWM slice.
func (pwm pwmGroup) ForceIRQ() {
	rp2.AtomicSet(&rp2.PWM.IRQ_CTRL[0].INTF, uint32(1)<<pwm.peripheral())
}

// IsIRQSet reports whether this slice has a pending enabled or forced interrupt.
func (pwm pwmGroup) IsIRQSet() bool {
	return rp2.PWM.IRQ_CTRL[0].INTS.Get()&(uint32(1)<<pwm.peripheral()) != 0
}
