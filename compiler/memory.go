package compiler

// This file implements runtime/memory.New and runtime/memory.MakeSlice. They
// need the GC layout of their type argument, which only the compiler knows.

import (
	"fmt"
	"go/types"

	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// isMemoryAlloc reports whether fn is an instance of runtime/memory.New or
// runtime/memory.MakeSlice.
func isMemoryAlloc(fn *ssa.Function) bool {
	origin := fn.Origin()
	if origin == nil || origin.Pkg == nil || origin.Pkg.Pkg.Path() != "runtime/memory" {
		return false
	}
	return origin.Name() == "New" || origin.Name() == "MakeSlice"
}

// createMemoryAlloc allocates the object or slice of a runtime/memory.New or
// runtime/memory.MakeSlice call in memory with the requested caps.
func (b *builder) createMemoryAlloc(fn *ssa.Function, instr *ssa.CallCommon) (llvm.Value, error) {
	elemType := fn.TypeArgs()[0]
	caps := b.getValue(instr.Args[0], getPos(instr))
	if fn.Origin().Name() == "MakeSlice" {
		return b.createMakeSlice(nil, types.NewSlice(elemType), instr.Args[1], instr.Args[2], caps, instr.Pos())
	}

	llvmType := b.getLLVMType(elemType)
	size := b.targetData.TypeAllocSize(llvmType)
	if size > (uint64(1)<<b.ptrBits)-1 {
		return llvm.Value{}, b.makeError(instr.Pos(), fmt.Sprintf("value is too big (%v bytes)", size))
	}
	sizeValue := llvm.ConstInt(b.uintptrType, size, false)
	layoutValue := b.createObjectLayout(llvmType, instr.Pos())
	align := b.targetData.ABITypeAlignment(llvmType)
	return b.createAllocCaps(sizeValue, layoutValue, align, caps, "memory.new"), nil
}
