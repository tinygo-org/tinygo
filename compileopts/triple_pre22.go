//go:build llvm15 || llvm16 || llvm17 || llvm18 || llvm19 || llvm20 || llvm21

package compileopts

// LLVMTriple returns the target triple for Clang and for LLVM modules.
// Before LLVM 22, the triple is used as is.
func LLVMTriple(triple string) string {
	return triple
}
