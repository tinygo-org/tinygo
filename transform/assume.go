package transform

import (
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// RemoveAssumes erases llvm.assume calls once the optimizer has used them.
// An assume keeps its operands alive, such as an otherwise unused slice cap
// parameter. The unwind assumptions of AddUnwindAssumptions remain.
func RemoveAssumes(mod llvm.Module) {
	assume := mod.NamedFunction("llvm.assume")
	if assume.IsNil() {
		return
	}
	signal := mod.NamedGlobal("runtime.unwindPendingSignal")
	var calls []llvm.Value
	for call := range llvmutil.Uses(assume) {
		if !call.IsACallInst().IsNil() && !isUnwindAssumption(call.Operand(0), signal) {
			calls = append(calls, call)
		}
	}
	for _, call := range calls {
		cond := call.Operand(0)
		call.EraseFromParentAsInstruction()
		eraseDeadInstruction(cond)
	}
}

func isUnwindAssumption(cond, signal llvm.Value) bool {
	if signal.IsNil() || cond.IsAInstruction().IsNil() || cond.InstructionOpcode() != llvm.Xor {
		return false
	}
	for i := 0; i < 2; i++ {
		op := cond.Operand(i)
		if !op.IsALoadInst().IsNil() && op.Operand(0) == signal {
			return true
		}
	}
	return false
}

// eraseDeadInstruction erases v and its operands when nothing else uses them.
func eraseDeadInstruction(v llvm.Value) {
	if v.IsAInstruction().IsNil() || hasUses(v) || v.InstructionOpcode() == llvm.Call || v.InstructionOpcode() == llvm.Load {
		return
	}
	var ops []llvm.Value
	for i := 0; i < v.OperandsCount(); i++ {
		ops = append(ops, v.Operand(i))
	}
	v.EraseFromParentAsInstruction()
	for _, op := range ops {
		eraseDeadInstruction(op)
	}
}
