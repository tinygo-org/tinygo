//go:build baremetal && !cortexm && !avr && !xtensa && !qemu && platformhooks

package interrupt

import "errors"

func platformInterruptEnable(num int) int

// Enable enables a CPU interrupt via the SoC's platform hook.
func (i Interrupt) Enable() error {
	if platformInterruptEnable(int(i.num)) != 0 {
		return errors.New("interrupt number out of range")
	}
	return nil
}
