package compiler

// This file implements functions that do certain safety checks that are
// required by the Go programming language.

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// createLookupBoundsCheck emits a bounds check before doing a lookup into a
// slice. This is required by the Go language spec: an index out of bounds must
// cause a panic.
// The caller should make sure that index is at least as big as arrayLen.
func (b *builder) createLookupBoundsCheck(arrayLen, index llvm.Value) {
	if b.info.isNoBounds() {
		// The //go:nobounds pragma was added to the function to avoid bounds
		// checking.
		return
	}

	// Extend arrayLen if it's too small.
	if index.Type().IntTypeWidth() > arrayLen.Type().IntTypeWidth() {
		// The index is bigger than the array length type, so extend it.
		arrayLen = b.CreateZExt(arrayLen, index.Type(), "")
	}

	// Now do the bounds check: index >= arrayLen
	outOfBounds := b.CreateICmp(llvm.IntUGE, index, arrayLen, "")
	b.createRuntimeAssert(outOfBounds, "lookup", "lookupPanic")
}

// createSliceBoundsCheck emits a bounds check before a slicing operation to make
// sure it is within bounds.
//
// This function is both used for slicing a slice (low and high have their
// normal meaning) and for creating a new slice, where 'capacity' means the
// biggest possible slice capacity, 'low' means len and 'high' means cap. The
// logic is the same in both cases.
//
// highLeMax must only be true if high is the length and max is the capacity of
// the same slice, so high > max cannot happen.
func (b *builder) createSliceBoundsCheck(capacity, low, high, max llvm.Value, lowType, highType, maxType *types.Basic, highLeMax bool) {
	if b.info.isNoBounds() {
		// The //go:nobounds pragma was added to the function to avoid bounds
		// checking.
		return
	}

	// Extend the capacity integer to be at least as wide as low and high.
	capacityType := capacity.Type()
	if low.Type().IntTypeWidth() > capacityType.IntTypeWidth() {
		capacityType = low.Type()
	}
	if high.Type().IntTypeWidth() > capacityType.IntTypeWidth() {
		capacityType = high.Type()
	}
	if max.Type().IntTypeWidth() > capacityType.IntTypeWidth() {
		capacityType = max.Type()
	}
	if capacityType != capacity.Type() {
		capacity = b.CreateZExt(capacity, capacityType, "")
	}

	// Extend low and high to be the same size as capacity.
	low = b.extendInteger(low, lowType, capacityType)
	high = b.extendInteger(high, highType, capacityType)
	max = b.extendInteger(max, maxType, capacityType)

	// Now do the bounds check: low > high || high > max || max > capacity.
	// Checks that can never fail are left out.
	outOfBounds := b.CreateICmp(llvm.IntUGT, low, high, "slice.lowhigh")
	if !highLeMax && high != max {
		outOfBounds2 := b.CreateICmp(llvm.IntUGT, high, max, "slice.highmax")
		outOfBounds = b.CreateOr(outOfBounds, outOfBounds2, "slice.lowmax")
	}
	if max != capacity {
		outOfBounds3 := b.CreateICmp(llvm.IntUGT, max, capacity, "slice.maxcap")
		outOfBounds = b.CreateOr(outOfBounds, outOfBounds3, "slice.lowcap")
	}
	b.createRuntimeAssert(outOfBounds, "slice", "slicePanic")
}

// createSliceToArrayPointerCheck adds a check for slice-to-array pointer
// conversions. This conversion was added in Go 1.17. For details, see:
// https://tip.golang.org/ref/spec#Conversions_from_slice_to_array_pointer
func (b *builder) createSliceToArrayPointerCheck(sliceLen llvm.Value, arrayLen int64) {
	// From the spec:
	// > If the length of the slice is less than the length of the array, a
	// > run-time panic occurs.
	arrayLenValue := llvm.ConstInt(b.uintptrType, uint64(arrayLen), false)
	isLess := b.CreateICmp(llvm.IntULT, sliceLen, arrayLenValue, "")
	b.createRuntimeAssert(isLess, "slicetoarray", "sliceToArrayPointerPanic")
}

// createUnsafeSliceStringCheck inserts a runtime check used for unsafe.Slice
// and unsafe.String. This function must panic if the ptr/len parameters are
// invalid.
func (b *builder) createUnsafeSliceStringCheck(name string, ptr, len llvm.Value, elementType llvm.Type, lenType *types.Basic) {
	// From the documentation of unsafe.Slice and unsafe.String:
	//   > At run time, if len is negative, or if ptr is nil and len is not
	//   > zero, a run-time panic occurs.
	// However, in practice, it is also necessary to check that the length is
	// not too big that a GEP wouldn't be possible without wrapping the pointer.
	// These two checks (non-negative and not too big) can be merged into one
	// using an unsigned greater than.

	// Make sure the len value is at least as big as a uintptr.
	len = b.extendInteger(len, lenType, b.uintptrType)

	// Determine the maximum slice size, and therefore the maximum value of the
	// len parameter.
	maxSize := b.maxSliceSize(elementType)
	maxSizeValue := llvm.ConstInt(len.Type(), maxSize, false)

	// Do the check. By using unsigned greater than for the length check, signed
	// negative values are also checked (which are very large numbers when
	// interpreted as signed values).
	zero := llvm.ConstInt(len.Type(), 0, false)
	lenOutOfBounds := b.CreateICmp(llvm.IntUGT, len, maxSizeValue, "")
	ptrIsNil := b.CreateICmp(llvm.IntEQ, ptr, llvm.ConstNull(ptr.Type()), "")
	lenIsNotZero := b.CreateICmp(llvm.IntNE, len, zero, "")
	assert := b.CreateAnd(ptrIsNil, lenIsNotZero, "")
	assert = b.CreateOr(assert, lenOutOfBounds, "")
	b.createRuntimeAssert(assert, name, "unsafeSlicePanic")
}

// createChanBoundsCheck creates a bounds check before creating a new channel to
// check that the value is not too big for runtime.chanMake.
func (b *builder) createChanBoundsCheck(elementSize uint64, bufSize llvm.Value, bufSizeType *types.Basic, pos token.Pos) {
	if b.info.isNoBounds() {
		// The //go:nobounds pragma was added to the function to avoid bounds
		// checking.
		return
	}

	// Make sure bufSize is at least as big as maxBufSize (an uintptr).
	bufSize = b.extendInteger(bufSize, bufSizeType, b.uintptrType)

	// Calculate (^uintptr(0)) >> 1, which is the max value that fits in an
	// uintptr if uintptrs were signed.
	maxBufSize := b.CreateLShr(llvm.ConstAllOnes(b.uintptrType), llvm.ConstInt(b.uintptrType, 1, false), "")
	if elementSize > maxBufSize.ZExtValue() {
		b.addError(pos, fmt.Sprintf("channel element type is too big (%v bytes)", elementSize))
		return
	}
	// Make the maxBufSize actually the maximum allowed value (in number of
	// elements in the channel buffer).
	maxBufElements := b.maxAllocationElements(maxBufSize.ZExtValue()/max(elementSize, 1), elementSize)
	maxBufSize = llvm.ConstInt(b.uintptrType, maxBufElements, false)

	// Make sure maxBufSize has the same type as bufSize.
	if maxBufSize.Type() != bufSize.Type() {
		maxBufSize = b.CreateZExt(maxBufSize, bufSize.Type(), "")
	}

	// Do the check for a too large (or negative) buffer size.
	bufSizeTooBig := b.CreateICmp(llvm.IntUGE, bufSize, maxBufSize, "")
	b.createRuntimeAssert(bufSizeTooBig, "chan", "chanMakePanic")
}

// needsNilCheck reports whether a pointer needs a nil check. It does not when
// the pointer cannot be nil or when it comes from unsafe code.
func needsNilCheck(inst ssa.Value) bool {
	switch inst := inst.(type) {
	case *ssa.Global:
		return false
	case *ssa.Alloc:
		// An alloc is never nil.
		return false
	case *ssa.FreeVar:
		// A free variable is allocated in a parent function and is thus never
		// nil.
		return false
	case *ssa.FieldAddr:
		// The base struct pointer was already nil checked when evaluating the FieldAddr.
		return false
	case *ssa.IndexAddr:
		// This pointer is the result of an index operation into a slice or
		// array. Such slices/arrays are already bounds checked so the pointer
		// must be a valid (non-nil) pointer. No nil checking is necessary.
		return false
	case *ssa.Convert:
		// This is a pointer that comes from a conversion from unsafe.Pointer.
		// Don't do nil checking because this is unsafe code and the code should
		// know what it is doing.
		// Note: all *ssa.Convert instructions that result in a pointer must
		// come from unsafe.Pointer. Testing here for unsafe.Pointer to be sure.
		return inst.X.Type().Underlying() != types.Typ[types.UnsafePointer]
	default:
		return true
	}
}

// constIndex returns the value of a constant index, or -1 when the index is
// not a constant.
func constIndex(v ssa.Value) int64 {
	c, ok := v.(*ssa.Const)
	if !ok || c.Value == nil {
		return -1
	}
	i, exact := constant.Int64Val(constant.ToInt(c.Value))
	if !exact || i < 0 {
		return -1
	}
	return i
}

// nonNilArray returns the array type of x when indexing x needs no nil check,
// or nil otherwise.
func nonNilArray(x ssa.Value) *types.Array {
	switch typ := x.Type().Underlying().(type) {
	case *types.Array:
		return typ
	case *types.Pointer:
		if arr, ok := typ.Elem().Underlying().(*types.Array); ok && !needsNilCheck(x) {
			return arr
		}
	}
	return nil
}

// indexMayPanic reports whether an Index or IndexAddr may panic. It does not
// when the array needs no nil check and the index is a constant within bounds.
func indexMayPanic(inst ssa.Instruction) bool {
	var x, index ssa.Value
	switch inst := inst.(type) {
	case *ssa.Index:
		x, index = inst.X, inst.Index
	case *ssa.IndexAddr:
		x, index = inst.X, inst.Index
	}
	arr := nonNilArray(x)
	if arr == nil {
		return true
	}
	i := constIndex(index)
	return i < 0 || i >= arr.Len()
}

// sliceMayPanic reports whether a Slice may panic. It does not when the array
// needs no nil check and all indices are constants within bounds.
func sliceMayPanic(expr *ssa.Slice) bool {
	arr := nonNilArray(expr.X)
	if arr == nil {
		return true
	}
	low, high, max := int64(0), arr.Len(), arr.Len()
	if expr.Low != nil {
		low = constIndex(expr.Low)
	}
	if expr.High != nil {
		high = constIndex(expr.High)
	}
	if expr.Max != nil {
		max = constIndex(expr.Max)
	}
	return low < 0 || high < 0 || max < 0 || low > high || high > max || max > arr.Len()
}

// createNilCheck checks whether the given pointer is nil, and panics if it is.
// It has no effect in well-behaved programs, but makes sure no uncaught nil
// pointer dereferences exist in valid Go code.
func (b *builder) createNilCheck(inst ssa.Value, ptr llvm.Value, blockPrefix string) {
	// Check whether we need to emit this check at all.
	if !ptr.IsAGlobalValue().IsNil() || !needsNilCheck(inst) {
		return
	}

	b.createNilCheckPointer(ptr, blockPrefix)
}

func (b *builder) createNilCheckPointer(ptr llvm.Value, blockPrefix string) {
	// Compare against nil.
	// We previously used a hack to make sure this wouldn't break escape
	// analysis, but this is not necessary anymore since
	// https://reviews.llvm.org/D60047 has been merged.
	// NOTE: We cannot use b.dataPtrNull here because ptr may be in the function address space.
	nilptr := llvm.ConstPointerNull(ptr.Type())
	isnil := b.CreateICmp(llvm.IntEQ, ptr, nilptr, "")

	// Emit the nil check in IR.
	b.createRuntimeAssert(isnil, blockPrefix, "nilPanic")
}

// createNegativeShiftCheck creates an assertion that panics if the given shift value is negative.
// This function assumes that the shift value is signed.
func (b *builder) createNegativeShiftCheck(shift llvm.Value) {
	if b.info.isNoBounds() {
		// Function disabled bounds checking - skip shift check.
		return
	}

	// isNegative = shift < 0
	isNegative := b.CreateICmp(llvm.IntSLT, shift, llvm.ConstInt(shift.Type(), 0, false), "")
	b.createRuntimeAssert(isNegative, "shift", "negativeShiftPanic")
}

// createDivideByZeroCheck asserts that y is not zero. If it is, a runtime panic
// will be emitted. This follows the Go specification which says that a divide
// by zero must cause a run time panic.
func (b *builder) createDivideByZeroCheck(y llvm.Value) {
	if b.info.isNoBounds() {
		return
	}

	// isZero = y == 0
	isZero := b.CreateICmp(llvm.IntEQ, y, llvm.ConstInt(y.Type(), 0, false), "")
	b.createRuntimeAssert(isZero, "divbyzero", "divideByZeroPanic")
}

// createRuntimeAssert is a common function to create a new branch on an assert
// bool, calling an assert func if the assert value is true (1).
func (b *builder) createRuntimeAssert(assert llvm.Value, blockPrefix, assertFunc string) {
	// Check whether we can resolve this check at compile time.
	if !assert.IsAConstantInt().IsNil() {
		val := assert.ZExtValue()
		if val == 0 {
			// Everything is constant so the check does not have to be emitted
			// in IR. This avoids emitting some redundant IR.
			return
		}
	}

	faultBlock := b.getRuntimeAssertBlock(blockPrefix, assertFunc)
	nextBlock := b.insertBasicBlock(blockPrefix + ".next")
	b.currentBlockInfo.exit = nextBlock // adjust outgoing block for phi nodes

	// Now branch to the out-of-bounds or the regular block.
	b.CreateCondBr(assert, faultBlock, nextBlock)

	// Ok: assert didn't trigger so continue normally.
	b.SetInsertPointAtEnd(nextBlock)
}

func (b *builder) getRuntimeAssertBlock(blockPrefix, assertFunc string) llvm.BasicBlock {
	if b.runtimeAssertBlocks == nil {
		b.runtimeAssertBlocks = make(map[string]llvm.BasicBlock)
	}
	// Each //go:nopanic check gets its own block, so that an error can point
	// to the check.
	nopanic := b.isNoPanicCheck(assertFunc)
	if block := b.runtimeAssertBlocks[assertFunc]; !block.IsNil() && !nopanic {
		return block
	}
	savedBlock := b.GetInsertBlock()
	block := b.ctx.AddBasicBlock(b.llvmFn, blockPrefix+".throw")
	if !nopanic {
		b.runtimeAssertBlocks[assertFunc] = block
	}
	b.SetInsertPointAtEnd(block)
	b.inFaultBlock = true
	if b.hasDeferFrame() {
		b.createFaultCheckpoint()
	}
	if nopanic {
		fnType, fn := b.getRuntimeFunction(assertFunc)
		b.createInvokeWithAnalysis(fnType, b.getNoPanicMarker(fnType, fn), []llvm.Value{llvm.Undef(b.dataPtrType)}, "", true, false)
	} else {
		b.createRuntimeInvoke(assertFunc, nil, "")
	}
	b.createUnwindReturnOrUnreachable()
	b.inFaultBlock = false
	b.SetInsertPointAtEnd(savedBlock)
	return block
}

// isNoPanicCheck returns whether a //go:nopanic kind of the current function
// covers the checks that call assertFunc.
func (b *builder) isNoPanicCheck(assertFunc string) bool {
	switch assertFunc {
	case "lookupPanic":
		// Index expressions.
		return b.info.isNoPanicIndex()
	case "slicePanic":
		// Slice expressions and the len and cap arguments of make.
		return b.info.isNoPanicSlice()
	default:
		return false
	}
}

// getNoPanicMarker returns a declaration that takes the place of the runtime
// function fn in a //go:nopanic check. See transform.CheckNoPanic.
func (b *builder) getNoPanicMarker(fnType llvm.Type, fn llvm.Value) llvm.Value {
	name := fn.Name() + "$nopanic"
	marker := b.mod.NamedFunction(name)
	if marker.IsNil() {
		marker = llvm.AddFunction(b.mod, name, fnType)
	}
	return marker
}

// extendInteger extends the value to at least targetType using a zero or sign
// extend. The resulting value is not truncated: it may still be bigger than
// targetType.
func (b *builder) extendInteger(value llvm.Value, valueType types.Type, targetType llvm.Type) llvm.Value {
	if value.Type().IntTypeWidth() < targetType.IntTypeWidth() {
		if valueType.Underlying().(*types.Basic).Info()&types.IsUnsigned != 0 {
			// Unsigned, so zero-extend to the target type.
			value = b.CreateZExt(value, targetType, "")
		} else {
			// Signed, so sign-extend to the target type.
			value = b.CreateSExt(value, targetType, "")
		}
	}
	return value
}

// createLenCapAssume tells LLVM that len <= cap, which it cannot infer from
// the separate len and cap values of a slice.
func (b *builder) createLenCapAssume(oldLen, oldCap llvm.Value) {
	if b.info.isNoBounds() {
		return
	}
	assume := b.mod.NamedFunction("llvm.assume")
	if assume.IsNil() {
		assume = llvm.AddFunction(b.mod, "llvm.assume", llvm.FunctionType(b.ctx.VoidType(), []llvm.Type{b.ctx.Int1Type()}, false))
	}
	call := b.CreateCall(assume.GlobalValueType(), assume, []llvm.Value{b.CreateICmp(llvm.IntULE, oldLen, oldCap, "")}, "")
	call.SetMetadata(b.ctx.MDKindID("tinygo.lencap"), b.ctx.MDNode(nil))
}

// lenIsUsed returns whether the length of slice v has a use other than
// reslicing. Without one, the assume keeps an otherwise dead length alive.
func lenIsUsed(v ssa.Value) bool {
	refs := v.Referrers()
	if refs == nil {
		return false
	}
	for _, ref := range *refs {
		switch ref := ref.(type) {
		case *ssa.IndexAddr:
			return true
		case *ssa.Slice:
			if ref.High == nil {
				return true
			}
		case *ssa.Call:
			if builtin, ok := ref.Call.Value.(*ssa.Builtin); ok {
				switch builtin.Name() {
				case "len", "copy", "append":
					return true
				}
			}
		}
	}
	return false
}
