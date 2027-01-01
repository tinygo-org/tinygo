package transform

import (
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// RemoveLenCapAssumes erases the len <= cap assumes of the compiler once the
// optimizer has used them. Each one keeps an otherwise unused cap alive.
func RemoveLenCapAssumes(mod llvm.Module) {
	assume := mod.NamedFunction("llvm.assume")
	if assume.IsNil() {
		return
	}
	kind := mod.Context().MDKindID("tinygo.lencap")
	var calls []llvm.Value
	for call := range llvmutil.Uses(assume) {
		if !call.IsACallInst().IsNil() && !call.Metadata(kind).IsNil() {
			calls = append(calls, call)
		}
	}
	for _, call := range calls {
		call.EraseFromParentAsInstruction()
	}
}
