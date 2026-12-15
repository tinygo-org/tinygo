package transform

import "tinygo.org/x/go-llvm"

// AVRReserveCallFrame adds a stack object to each function that passes stack arguments.
// AVR then reserves the call frame and does not set SP through Z (llvm/llvm-project#245758).
func AVRReserveCallFrame(mod llvm.Module) {
	td := llvm.NewTargetData(mod.DataLayout())
	defer td.Dispose()
	ctx := mod.Context()
	i8 := ctx.Int8Type()
	builder := ctx.NewBuilder()
	defer builder.Dispose()
	for fn := mod.FirstFunction(); !fn.IsNil(); fn = llvm.NextFunction(fn) {
		if fn.IsDeclaration() || !avrHasStackArgCall(td, fn) {
			continue
		}
		entry := fn.EntryBasicBlock()
		builder.SetInsertPointBefore(entry.FirstInstruction())
		slot := builder.CreateAlloca(i8, "avr.callframe")
		store := builder.CreateStore(llvm.ConstInt(i8, 0, false), slot)
		store.SetVolatile(true)
	}
}

func avrHasStackArgCall(td llvm.TargetData, fn llvm.Value) bool {
	for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
		for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if inst.IsACallInst().IsNil() && inst.IsAInvokeInst().IsNil() {
				continue
			}
			if !inst.IsAIntrinsicInst().IsNil() || !inst.IsAInlineAsm().IsNil() {
				continue
			}
			fnType := inst.CalledFunctionType()
			if fnType.IsFunctionVarArg() {
				return true
			}
			size := uint64(0)
			for _, t := range fnType.ParamTypes() {
				size += avrArgSize(td, t)
			}
			if size > 18 {
				return true
			}
		}
	}
	return false
}

// avrArgSize returns the number of argument registers a parameter uses.
func avrArgSize(td llvm.TargetData, t llvm.Type) uint64 {
	switch t.TypeKind() {
	case llvm.StructTypeKind:
		n := uint64(0)
		for _, e := range t.StructElementTypes() {
			n += avrArgSize(td, e)
		}
		return n
	case llvm.ArrayTypeKind:
		return uint64(t.ArrayLength()) * avrArgSize(td, t.ElementType())
	}
	n := td.TypeStoreSize(t)
	return n + n%2
}
