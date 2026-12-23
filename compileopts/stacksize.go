package compileopts

import "fmt"

// CheckStackSize returns an error if size could misalign the stack on triple.
// See the S field in https://llvm.org/docs/LangRef.html#data-layout.
func CheckStackSize(triple string, size uint64) error {
	align := uint64(16)
	switch CanonicalArchName(triple) {
	case "arm", "mips":
		align = 8
	}
	if size%align != 0 {
		return fmt.Errorf("stack size %d must be a multiple of %d for %s", size, align, triple)
	}
	return nil
}
