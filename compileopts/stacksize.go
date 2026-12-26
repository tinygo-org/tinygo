package compileopts

import "fmt"

// checkStackSize returns an error if size could misalign the stack. The
// strictest supported targets, such as RISC-V, need 16 bytes.
func checkStackSize(size uint64) error {
	if size%16 != 0 {
		return fmt.Errorf("stack size %d must be a multiple of 16", size)
	}
	return nil
}
