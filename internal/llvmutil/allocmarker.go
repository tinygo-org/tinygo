package llvmutil

import (
	"slices"

	"tinygo.org/x/go-llvm"
)

// BlockGlobalAllocPromotion stops GlobalOpt promoting allocations to globals.
// LLVM 24 removed this promotion (llvm/llvm-project#233797).
func BlockGlobalAllocPromotion(mod llvm.Module) {
	ctx := mod.Context()
	ptrType := llvm.PointerType(ctx.Int8Type(), 0)
	marker := llvm.AddFunction(mod, "tinygo.gc.alloc.marker", llvm.FunctionType(ctx.VoidType(), []llvm.Type{ptrType}, false))
	// GlobalOpt rejects any call use, so the marker does not need to capture
	// the allocation. A capture stops GVN from forwarding stores past calls.
	marker.AddAttributeAtIndex(1, ctx.CreateEnumAttribute(llvm.AttributeKindID(NoCaptureAttrName()), 0))

	builder := mod.NewBuilder()
	defer builder.Dispose()
	var marked bool
	for _, name := range []string{"runtime.alloc", "runtime.alloc_noheap"} {
		alloc := mod.NamedFunction(name)
		for call := range Uses(alloc) {
			if call.IsACallInst().IsNil() || call.CalledValue() != alloc {
				continue
			}
			if isPointerFreeAllocation(call) {
				continue
			}

			// GlobalOpt may otherwise turn this allocation into an untyped
			// global, hiding its pointer fields from makeGCGlobalRoots.
			next := llvm.NextInstruction(call)
			if next.IsNil() {
				continue
			}
			builder.SetInsertPointBefore(next)
			builder.CreateCall(marker.GlobalValueType(), marker, []llvm.Value{call}, "")
			marked = true
		}
	}
	if !marked {
		marker.EraseFromParentAsFunction()
	}
}

func isPointerFreeAllocation(call llvm.Value) bool {
	const noPointerLayout = 3

	layout := call.Operand(1)
	return !layout.IsAConstantExpr().IsNil() &&
		layout.Opcode() == llvm.IntToPtr &&
		!layout.Operand(0).IsAConstantInt().IsNil() &&
		layout.Operand(0).ZExtValue() == noPointerLayout
}

// RemoveGlobalAllocPromotionMarker removes the calls that BlockGlobalAllocPromotion inserted.
func RemoveGlobalAllocPromotionMarker(mod llvm.Module) {
	marker := mod.NamedFunction("tinygo.gc.alloc.marker")
	if marker.IsNil() {
		return
	}
	for _, call := range slices.Collect(Uses(marker)) {
		call.EraseFromParentAsInstruction()
	}
	marker.EraseFromParentAsFunction()
}
