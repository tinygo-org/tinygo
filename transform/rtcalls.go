package transform

// This file implements several small optimizations of runtime and reflect
// calls.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// OptimizeStringToBytes transforms runtime.stringToBytes(...) calls into const
// []byte slices whenever possible. This optimizes the following pattern:
//
//	w.Write([]byte("foo"))
//
// where Write does not store to the slice.
func OptimizeStringToBytes(mod llvm.Module) {
	stringToBytes := mod.NamedFunction("runtime.stringToBytes")
	if stringToBytes.IsNil() {
		// nothing to optimize
		return
	}

	for _, call := range getUses(stringToBytes) {
		strptr := call.Operand(0)
		strlen := call.Operand(1)

		// strptr is always constant because strings are always constant.

		var pointerUses []llvm.Value
		canConvertPointer := true
		for _, use := range getUses(call) {
			if use.IsAExtractValueInst().IsNil() {
				// Expected an extractvalue, but this is something else.
				canConvertPointer = false
				break
			}
			switch use.Type().TypeKind() {
			case llvm.IntegerTypeKind:
				// A length (len or cap). Propagate the length value.
				// This can always be done because the byte slice is always the
				// same length as the original string.
				use.ReplaceAllUsesWith(strlen)
				use.EraseFromParentAsInstruction()
			case llvm.PointerTypeKind:
				// The string pointer itself.
				if !isReadOnly(use) {
					// There is a store to the byte slice. This means that none
					// of the pointer uses can't be propagated.
					canConvertPointer = false
					break
				}
				// It may be that the pointer value can be propagated, if all of
				// the pointer uses are readonly.
				pointerUses = append(pointerUses, use)
			default:
				// should not happen
				panic("unknown return type of runtime.stringToBytes: " + use.Type().String())
			}
		}
		if canConvertPointer {
			// All pointer uses are readonly, so they can be converted.
			for _, use := range pointerUses {
				use.ReplaceAllUsesWith(strptr)
				use.EraseFromParentAsInstruction()
			}

			// Call to runtime.stringToBytes can be eliminated: both the input
			// and the output is constant.
			call.EraseFromParentAsInstruction()
		}
	}
}

// OptimizeStringEqual optimizes runtime.stringEqual(...) calls where at least
// one side has a constant length:
//
//   - If one of the lengths is zero, the call is replaced with a length
//     comparison. This converts str == "" into len(str) == 0.
//   - If both lengths are constant and differ, the result is false.
//   - If one side is a constant string of length C with 0 < C <= inlineLimit,
//     the call is replaced with an inline length check followed (only when
//     the lengths match) by a few unaligned integer loads of the other string
//     that are compared against integer constants built from the literal.
//
// An inlineLimit of zero disables the inline expansion. If fastUnaligned is
// false, the target cannot do unaligned loads efficiently (the backend would
// split them into byte loads, shifts and ors), so the expansion compares one
// byte at a time instead.
func OptimizeStringEqual(mod llvm.Module, inlineLimit int, fastUnaligned bool) {
	stringEqual := mod.NamedFunction("runtime.stringEqual")
	if stringEqual.IsNil() {
		// nothing to optimize
		return
	}

	builder := mod.NewBuilder()
	defer builder.Dispose()

	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	bigEndian := targetData.ByteOrder() == llvm.BigEndian
	// Use the widest native integer type (up to 64 bits) for the loads.
	maxChunk := 1
	for _, width := range []int{16, 32, 64} {
		if nativeIntWidth(mod.DataLayout(), width) {
			maxChunk = width / 8
		}
	}
	if !fastUnaligned {
		maxChunk = 1
	}

	// The helper functions are built with a separate builder, so that they
	// don't get the debug location of a call site.
	helperBuilder := mod.NewBuilder()
	defer helperBuilder.Dispose()
	expander := &stringEqualExpander{
		mod:           mod,
		builder:       builder,
		helperBuilder: helperBuilder,
		maxChunk:      maxChunk,
		bigEndian:     bigEndian,
		helpers:       map[string]llvm.Value{},
	}
	for _, call := range getUses(stringEqual) {
		str1ptr := call.Operand(0)
		str1len := call.Operand(1)
		str2ptr := call.Operand(2)
		str2len := call.Operand(3)

		zero := llvm.ConstInt(str1len.Type(), 0, false)
		if str1len == zero || str2len == zero {
			builder.SetInsertPointBefore(call)
			icmp := builder.CreateICmp(llvm.IntEQ, str1len, str2len, "")
			call.ReplaceAllUsesWith(icmp)
			call.EraseFromParentAsInstruction()
			continue
		}

		if inlineLimit <= 0 {
			continue
		}

		// Both lengths constant but different: the strings can't be equal.
		if !str1len.IsAConstantInt().IsNil() && !str2len.IsAConstantInt().IsNil() &&
			str1len.ZExtValue() != str2len.ZExtValue() {
			call.ReplaceAllUsesWith(llvm.ConstInt(call.Type(), 0, false))
			call.EraseFromParentAsInstruction()
			continue
		}

		// Find the side that is a constant string. Prefer the second operand,
		// which is where the compiler puts the literal in s == "lit".
		lit, litOK := constStringBytes(str2ptr, str2len, targetData)
		varptr, varlen := str1ptr, str1len
		if !litOK {
			lit, litOK = constStringBytes(str1ptr, str1len, targetData)
			varptr, varlen = str2ptr, str2len
		}
		if !litOK {
			continue
		}

		// If the other side is also a constant string, fold the comparison.
		if other, ok := constStringBytes(varptr, varlen, targetData); ok {
			result := uint64(0)
			if string(other) == string(lit) {
				result = 1
			}
			call.ReplaceAllUsesWith(llvm.ConstInt(call.Type(), result, false))
			call.EraseFromParentAsInstruction()
			continue
		}

		if len(lit) > inlineLimit {
			// Too long: keep the call. (Guarding the call with an inline
			// length check was measured to increase code size at -opt=z,
			// and at other levels LLVM inlines runtime.stringEqual anyway.)
			continue
		}
		expander.expand(call, varptr, varlen, lit)
	}
}

// OptimizeStringFromBytes removes the copy in runtime.stringFromBytes calls
// when the string is only read by calls in the same basic block, or after
// bounds checks that branch to a panic. This optimizes the following pattern:
//
//	utf8.RuneCountInString(string(p))
func OptimizeStringFromBytes(mod llvm.Module) {
	stringFromBytes := mod.NamedFunction("runtime.stringFromBytes")
	if stringFromBytes.IsNil() {
		// nothing to optimize
		return
	}

	for _, call := range getUses(stringFromBytes) {
		var strLen, strPtr []llvm.Value
		ok := true
		for use := range llvmutil.Uses(call) {
			if use.IsAExtractValueInst().IsNil() {
				ok = false
				break
			}
			if use.Type().TypeKind() == llvm.PointerTypeKind {
				strPtr = append(strPtr, use)
			} else {
				strLen = append(strLen, use)
			}
		}
		for _, ptr := range strPtr {
			if !ok || !isTransientReadOnlyPointer(call, ptr) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}

		srcPtr := call.Operand(0)
		srcLen := call.Operand(1)
		for _, ptr := range strPtr {
			ptr.ReplaceAllUsesWith(srcPtr)
			ptr.EraseFromParentAsInstruction()
		}
		for _, l := range strLen {
			l.ReplaceAllUsesWith(srcLen)
			l.EraseFromParentAsInstruction()
		}
		call.EraseFromParentAsInstruction()
	}
}

// isTransientReadOnlyPointer returns whether ptr can alias the source bytes
// when only calls read it, none keep it and nothing writes before the last read.
func isTransientReadOnlyPointer(conversion, ptr llvm.Value) bool {
	block := conversion.InstructionParent()
	if !hasUses(ptr) {
		return true
	}
	pending := make(map[llvm.Value]bool)
	source := originOf(conversion.Operand(0))
	for use := range llvmutil.Uses(ptr) {
		if isTrackPointer(use, ptr) {
			// The copy needs no GC root once it is removed.
			continue
		}
		// The string must be used only by direct calls, as in f(string(b)).
		if use.IsACallInst().IsNil() {
			return false
		}
		callee := use.CalledValue()
		if callee.IsAFunction().IsNil() {
			return false
		}
		if !callWritesOnlyLocal(use, callee, source) {
			return false
		}
		// The callee must not keep the pointer, including by returning it.
		if !isNoCaptureArg(use, ptr) {
			return false
		}
		// Variadic positions have no parameter attributes, so they count as captures.
		for i := callee.ParamsCount(); i < use.OperandsCount(); i++ {
			if use.Operand(i) == ptr {
				return false
			}
		}
		pending[use] = true
	}

	// Walk from the conversion to the last use. Any instruction that might
	// write memory before then could modify the bytes the string refers to.
	// A use the walk does not reach stays pending.
	visited := map[llvm.BasicBlock]bool{block: true}
	inst := llvm.NextInstruction(conversion)
	for !inst.IsNil() && len(pending) > 0 {
		if pending[inst] {
			delete(pending, inst)
			inst = llvm.NextInstruction(inst)
			continue
		}
		if !inst.IsABranchInst().IsNil() {
			next, ok := onlyLiveSuccessor(inst)
			if !ok || visited[next] {
				return false
			}
			visited[next] = true
			inst = next.FirstInstruction()
			continue
		}
		switch inst.InstructionOpcode() {
		case llvm.Store:
			// Stores to allocas that cannot alias the source are compiler
			// temporaries.
			if source.mayAlias(originOf(inst.Operand(1))) {
				return false
			}
		// Calls that cannot write the source, such as readonly intrinsics or llvm.dbg.*,
		// could be accepted. The test corpus showed no benefit on native targets.
		case llvm.Call:
			callee := inst.CalledValue()
			name := callee.Name()
			if name == "runtime.trackPointer" {
				// Becomes a store to the GC stack slot in MakeGCStackSlots.
				break
			}
			if !callee.IsAFunction().IsNil() && writesConsoleOnly(callee) {
				break
			}
			// Lifetime markers make the source bytes undefined (LangRef, Lifetime
			// Intrinsics). LLVM 23 removed the size operand, so the pointer is last.
			if !strings.HasPrefix(name, "llvm.lifetime.") ||
				source.mayAlias(originOf(inst.Operand(inst.OperandsCount()-2))) {
				return false
			}
		case llvm.Alloca, llvm.ExtractValue, llvm.InsertValue, llvm.GetElementPtr, llvm.BitCast,
			llvm.ICmp, llvm.Select, llvm.ZExt, llvm.SExt, llvm.Trunc,
			llvm.Add, llvm.Sub, llvm.Mul, llvm.And, llvm.Or, llvm.Xor,
			llvm.Shl, llvm.LShr, llvm.AShr, llvm.Load, llvm.PHI:
		default:
			// Anything else may write, including memcpy, atomics, fences and other calls.
			return false
		}
		inst = llvm.NextInstruction(inst)
	}
	return len(pending) == 0
}

// onlyLiveSuccessor returns the block a branch continues to when every other
// target is a panic, such as a bounds check.
func onlyLiveSuccessor(br llvm.Value) (llvm.BasicBlock, bool) {
	var next llvm.BasicBlock
	for i := 0; i < br.SuccessorsCount(); i++ {
		succ := br.Successor(i)
		if isPanicBlock(succ) {
			continue
		}
		if !next.IsNil() {
			return llvm.BasicBlock{}, false
		}
		next = succ
	}
	if next.IsNil() {
		return llvm.BasicBlock{}, false
	}
	// Another predecessor could write the bytes before reaching the use.
	use := next.AsValue().FirstUse()
	if use.IsNil() || !use.NextUse().IsNil() || use.User() != br {
		return llvm.BasicBlock{}, false
	}
	return next, true
}

// isPanicBlock returns whether the block ends in unreachable or calls a panic
// helper. On wasm these helpers return to unwind the stack.
func isPanicBlock(block llvm.BasicBlock) bool {
	if !block.LastInstruction().IsAUnreachableInst().IsNil() {
		return true
	}
	for inst := block.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
		if !inst.IsACallInst().IsNil() && unwindOnlyPanics[inst.CalledValue().Name()] {
			return true
		}
	}
	return false
}

// isReadOnlyFunction returns whether the function is known not to write any
// memory.
func isReadOnlyFunction(fn llvm.Value) bool {
	if !fn.GetEnumFunctionAttribute(llvm.AttributeKindID("readnone")).IsNil() ||
		!fn.GetEnumFunctionAttribute(llvm.AttributeKindID("readonly")).IsNil() {
		return true
	}
	return readMemoryEffects(fn).onlyReadsMemory()
}

// callWritesOnlyLocal returns whether the call writes only callee-local memory
// or allocas that do not alias source.
func callWritesOnlyLocal(call, callee llvm.Value, source pointerOrigin) bool {
	if writesConsoleOnly(callee) {
		return true
	}
	if !writesArgsOnly(callee) {
		return writesOnlyLocalMemory(callee, 0)
	}
	for i := 0; i < callee.ParamsCount(); i++ {
		arg := call.Operand(i)
		if arg.Type().TypeKind() != llvm.PointerTypeKind {
			continue
		}
		readonly := !callee.GetEnumAttributeAtIndex(i+1, llvm.AttributeKindID("readonly")).IsNil()
		local := !source.mayAlias(originOf(arg)) || !arg.IsAUndefValue().IsNil() || !arg.IsAConstantPointerNull().IsNil()
		if !readonly && !local {
			return false
		}
	}
	return true
}

func writesConsoleOnly(fn llvm.Value) bool {
	return !fn.GetStringAttributeAtIndex(-1, llvmutil.WritesConsoleOnlyAttrName).IsNil()
}

func writesArgsOnly(fn llvm.Value) bool {
	return !fn.GetStringAttributeAtIndex(-1, llvmutil.WritesArgsOnlyAttrName).IsNil()
}

// writesOnlyLocalMemory returns whether fn writes only to its own allocas.
func writesOnlyLocalMemory(fn llvm.Value, depth int) bool {
	if isReadOnlyFunction(fn) {
		return true
	}
	if fn.IsDeclaration() || depth > 4 {
		return false
	}
	// At depth > 0 an argument is a caller alloca or a readonly parameter.
	isLocal := func(ptr llvm.Value) bool {
		if !ptr.IsAUndefValue().IsNil() || !ptr.IsAConstantPointerNull().IsNil() {
			return true
		}
		return isLocalAlloca(ptr) || (depth > 0 && isArgumentPointer(ptr))
	}
	for bb := range llvmutil.BasicBlocks(fn) {
		for inst := range llvmutil.Instructions(bb) {
			if !inst.IsABranchInst().IsNil() {
				// Br was split in two opcodes in LLVM 23.
				continue
			}
			switch inst.InstructionOpcode() {
			case llvm.Store:
				if !isLocal(inst.Operand(1)) {
					return false
				}
			case llvm.Call:
				callee := inst.CalledValue()
				if callee.IsAFunction().IsNil() {
					return false
				}
				if strings.HasPrefix(callee.Name(), "llvm.lifetime.") || isReadOnlyFunction(callee) {
					continue
				}
				// The optimizer removes each //go:nopanic marker, or
				// CheckNoPanic fails the build. A marker call never runs.
				if isNoPanicMarker(callee) {
					continue
				}
				for i := 0; i < callee.ParamsCount(); i++ {
					arg := inst.Operand(i)
					if arg.Type().TypeKind() == llvm.PointerTypeKind && !isLocal(arg) &&
						callee.GetEnumAttributeAtIndex(i+1, llvm.AttributeKindID("readonly")).IsNil() {
						return false
					}
				}
				if readMemoryEffects(callee).onlyAccessesArgMem() || writesArgsOnly(callee) {
					// memory(argmem: ...) only writes through arguments, which were
					// checked above.
					continue
				}
				if !writesOnlyLocalMemory(callee, depth+1) {
					return false
				}
			case llvm.Ret, llvm.Switch, llvm.Unreachable, llvm.Load, llvm.Alloca,
				llvm.GetElementPtr, llvm.BitCast, llvm.PHI, llvm.Select, llvm.ICmp,
				llvm.ExtractValue, llvm.InsertValue, llvm.ZExt, llvm.SExt, llvm.Trunc,
				llvm.Add, llvm.Sub, llvm.Mul, llvm.And, llvm.Or, llvm.Xor,
				llvm.Shl, llvm.LShr, llvm.AShr, llvm.UDiv, llvm.URem:
			default:
				// Atomics, fences, invoke and anything unknown.
				return false
			}
		}
	}
	return true
}

// isLocalAlloca returns whether ptr is derived from an alloca.
func isLocalAlloca(ptr llvm.Value) bool {
	return !ptr.UnderlyingObject().IsAAllocaInst().IsNil()
}

// isArgumentPointer returns whether ptr is derived from a function parameter.
func isArgumentPointer(ptr llvm.Value) bool {
	return !ptr.UnderlyingObject().IsAArgument().IsNil()
}

// isNoCaptureArg returns whether param is fully nocapture in call. This rejects
// captures(ret: ...), which allows a returned alias (LangRef, Parameter Attributes).
func isNoCaptureArg(call, param llvm.Value) bool {
	fn := call.CalledValue()
	kind := llvm.AttributeKindID(llvmutil.NoCaptureAttrName())
	for i := 0; i < fn.ParamsCount(); i++ {
		if call.Operand(i) == param && !llvmutil.IsNoCapture(fn.GetEnumAttributeAtIndex(i+1, kind)) {
			return false
		}
	}
	return true
}

// pointerOrigin describes what a pointer may point to. Allocas are tracked
// through GEPs, bitcasts, selects and phis. Anything else is unknown.
type pointerOrigin struct {
	allocas []llvm.Value
	// An unknown origin can only reach allocas whose address escaped.
	unknown bool
}

func originOf(ptr llvm.Value) pointerOrigin {
	var o pointerOrigin
	o.collect(ptr, map[llvm.Value]bool{})
	return o
}

func (o *pointerOrigin) collect(ptr llvm.Value, seen map[llvm.Value]bool) {
	if seen[ptr] {
		return
	}
	seen[ptr] = true
	switch {
	case !ptr.IsAAllocaInst().IsNil():
		o.allocas = append(o.allocas, ptr)
	case !ptr.IsAGetElementPtrInst().IsNil(), !ptr.IsABitCastInst().IsNil():
		o.collect(ptr.Operand(0), seen)
	case !ptr.IsASelectInst().IsNil():
		o.collect(ptr.Operand(1), seen)
		o.collect(ptr.Operand(2), seen)
	case !ptr.IsAPHINode().IsNil():
		for i := 0; i < ptr.IncomingCount(); i++ {
			o.collect(ptr.IncomingValue(i), seen)
		}
	default:
		o.unknown = true
	}
}

// mayAlias returns whether the memory o points to may overlap memory target
// points to. An unknown origin only reaches an alloca whose address escaped.
// If target is unknown the answer is always yes.
func (o pointerOrigin) mayAlias(target pointerOrigin) bool {
	if target.unknown {
		return true
	}
	for _, t := range target.allocas {
		if slices.Contains(o.allocas, t) {
			return true
		}
		if o.unknown && allocaEscapes(t, map[llvm.Value]bool{}) {
			return true
		}
	}
	return false
}

// allocaEscapes returns whether the address of the alloca may be stored or
// captured.
func allocaEscapes(ptr llvm.Value, seen map[llvm.Value]bool) bool {
	if seen[ptr] {
		return false
	}
	seen[ptr] = true
	for use := range llvmutil.Uses(ptr) {
		switch {
		case !use.IsALoadInst().IsNil():
		case !use.IsAStoreInst().IsNil():
			if use.Operand(0) == ptr {
				return true
			}
		case !use.IsAGetElementPtrInst().IsNil(), !use.IsABitCastInst().IsNil(),
			!use.IsASelectInst().IsNil(), !use.IsAPHINode().IsNil():
			if allocaEscapes(use, seen) {
				return true
			}
		case !use.IsACallInst().IsNil():
			callee := use.CalledValue()
			if callee.IsAFunction().IsNil() || !isNoCaptureArg(use, ptr) {
				return true
			}
			for i := callee.ParamsCount(); i < use.OperandsCount()-1; i++ {
				if use.Operand(i) == ptr {
					return true
				}
			}
		default:
			return true
		}
	}
	return false
}

// isTrackPointer returns whether use is a call to runtime.trackPointer that
// tracks ptr.
func isTrackPointer(use, ptr llvm.Value) bool {
	if use.IsACallInst().IsNil() || use.CalledValue().Name() != "runtime.trackPointer" {
		return false
	}
	return use.Operand(0) == ptr && use.Operand(1) != ptr
}

// stringEqualExpander replaces runtime.stringEqual calls against constant
// strings with calls to small alwaysinline helper functions, one per constant
// string:
//
//	define internal i1 @"runtime.stringEqual:abc"(ptr %s.data, i32 %s.len) alwaysinline {
//	entry:
//	  %len = icmp eq i32 %s.len, 3
//	  br i1 %len, label %compare, label %exit
//	compare:
//	  %a = load i16, ptr %s.data, align 1           ; bytes 0-1
//	  %b = load i16, ptr (%s.data + 1), align 1     ; bytes 1-2 (overlapping)
//	  %x = or (xor %a, 0x6261), (xor %b, 0x6362)    ; little endian
//	  %bytes = icmp eq i16 %x, 0
//	  br label %exit
//	exit:
//	  %result = phi i1 [ false, %entry ], [ %bytes, %compare ]
//	  ret i1 %result
//	}
//
// The loads are only executed when the lengths match, so the other string is
// never read out of bounds. The helpers are inlined by the LLVM inliner, which
// (unlike this pass) correctly splits basic blocks with debug records.
type stringEqualExpander struct {
	mod           llvm.Module
	builder       llvm.Builder // for the call sites
	helperBuilder llvm.Builder // for the helper functions (no debug location)
	maxChunk      int
	bigEndian     bool
	helpers       map[string]llvm.Value // key: length type + constant string
}

func (e *stringEqualExpander) expand(call, varptr, varlen llvm.Value, lit []byte) {
	lengthType := varlen.Type()
	key := lengthType.String() + ":" + string(lit)
	helper, ok := e.helpers[key]
	if !ok {
		helper = e.createHelper(lit, varptr.Type(), lengthType)
		e.helpers[key] = helper
	}
	e.builder.SetInsertPointBefore(call) // also sets the debug location
	result := e.builder.CreateCall(helper.GlobalValueType(), helper, []llvm.Value{varptr, varlen}, "")
	call.ReplaceAllUsesWith(result)
	call.EraseFromParentAsInstruction()
}

func (e *stringEqualExpander) createHelper(lit []byte, ptrType, lengthType llvm.Type) llvm.Value {
	ctx := e.mod.Context()
	i1 := ctx.Int1Type()
	i8 := ctx.Int8Type()
	fnType := llvm.FunctionType(i1, []llvm.Type{ptrType, lengthType}, false)
	fn := llvm.AddFunction(e.mod, "runtime.stringEqual:const", fnType)
	fn.SetLinkage(llvm.InternalLinkage)
	fn.SetUnnamedAddr(true)
	for _, attr := range []string{"alwaysinline", "nounwind", "willreturn"} {
		fn.AddFunctionAttr(ctx.CreateEnumAttribute(llvm.AttributeKindID(attr), 0))
	}
	ptr := fn.Param(0)
	ptr.SetName("s.data")
	length := fn.Param(1)
	length.SetName("s.len")

	entry := ctx.AddBasicBlock(fn, "entry")
	compare := ctx.AddBasicBlock(fn, "compare")
	exit := ctx.AddBasicBlock(fn, "exit")
	b := e.helperBuilder

	// Length check.
	b.SetInsertPointAtEnd(entry)
	lenEq := b.CreateICmp(llvm.IntEQ, length, llvm.ConstInt(lengthType, uint64(len(lit)), false), "len")
	b.CreateCondBr(lenEq, compare, exit)

	// Compare the contents with a few (possibly overlapping) loads of the
	// largest power-of-two size that fits.
	size := e.maxChunk
	for size > len(lit) {
		size /= 2
	}
	chunkType := ctx.IntType(size * 8)
	falseValue := llvm.ConstInt(i1, 0, false)
	incomingValues := []llvm.Value{falseValue}
	incomingBlocks := []llvm.BasicBlock{entry}
	var acc llvm.Value
	block := compare
	b.SetInsertPointAtEnd(block)
	for offset := 0; offset < len(lit); offset += size {
		if offset+size > len(lit) {
			// Overlap with the previous chunk to cover the tail.
			offset = len(lit) - size
		}
		chunkPtr := ptr
		if offset != 0 {
			chunkPtr = b.CreateInBoundsGEP(i8, ptr, []llvm.Value{llvm.ConstInt(lengthType, uint64(offset), false)}, "")
		}
		load := b.CreateLoad(chunkType, chunkPtr, "")
		load.SetAlignment(1)
		var bits uint64
		for i := 0; i < size; i++ {
			c := uint64(lit[offset+i])
			if e.bigEndian {
				bits |= c << (8 * (size - 1 - i))
			} else {
				bits |= c << (8 * i)
			}
		}
		if size == 1 && offset+1 < len(lit) {
			// Byte loads: exit early on the first mismatch, like the
			// unrolled loop in runtime.stringEqual. Or-ing all bytes
			// together would need more instructions and registers.
			next := ctx.AddBasicBlock(fn, "compare")
			next.MoveBefore(exit)
			eq := b.CreateICmp(llvm.IntEQ, load, llvm.ConstInt(chunkType, bits, false), "")
			b.CreateCondBr(eq, next, exit)
			incomingValues = append(incomingValues, falseValue)
			incomingBlocks = append(incomingBlocks, block)
			block = next
			b.SetInsertPointAtEnd(block)
			continue
		}
		diff := b.CreateXor(load, llvm.ConstInt(chunkType, bits, false), "")
		if acc.IsNil() {
			acc = diff
		} else {
			acc = b.CreateOr(acc, diff, "")
		}
	}
	bytesEq := b.CreateICmp(llvm.IntEQ, acc, llvm.ConstInt(chunkType, 0, false), "bytes")
	b.CreateBr(exit)
	incomingValues = append(incomingValues, bytesEq)
	incomingBlocks = append(incomingBlocks, block)

	// Merge the results.
	b.SetInsertPointAtEnd(exit)
	phi := b.CreatePHI(i1, "result")
	phi.AddIncoming(incomingValues, incomingBlocks)
	b.CreateRet(phi)
	return fn
}

// constStringBytes returns the contents of the constant string with the given
// pointer and length, if both are constant and the pointer points into a
// constant global with a known initializer.
func constStringBytes(ptr, length llvm.Value, targetData llvm.TargetData) ([]byte, bool) {
	if length.IsAConstantInt().IsNil() {
		return nil, false
	}
	n := length.ZExtValue()
	offset := uint64(0)
	for !ptr.IsAConstantExpr().IsNil() && ptr.Opcode() == llvm.GetElementPtr {
		// Only handle constant GEPs with an integer offset.
		off, ok := constGEPOffset(ptr, targetData)
		if !ok {
			return nil, false
		}
		offset += off
		ptr = ptr.Operand(0)
	}
	global := ptr.IsAGlobalVariable()
	if global.IsNil() || !global.IsGlobalConstant() || global.IsDeclaration() {
		return nil, false
	}
	switch global.Linkage() {
	case llvm.InternalLinkage, llvm.PrivateLinkage, llvm.ExternalLinkage:
	default:
		// The initializer might be replaced at link time.
		return nil, false
	}
	init := global.Initializer()
	initType := init.Type()
	if initType.TypeKind() != llvm.ArrayTypeKind || initType.ElementType() != initType.Context().Int8Type() {
		return nil, false
	}
	var data []byte
	switch {
	case !init.IsAConstantAggregateZero().IsNil():
		data = make([]byte, initType.ArrayLength())
	case !init.IsAConstantArray().IsNil(), !init.IsAUndefValue().IsNil():
		// Not plain bytes (or undef/poison, which also matches IsAUndefValue).
		return nil, false
	default:
		// The only remaining kind of [N x i8] constant is a
		// ConstantDataArray.
		data = []byte(init.ConstGetAsString())
	}
	if offset > uint64(len(data)) || n > uint64(len(data))-offset {
		return nil, false
	}
	return data[offset : offset+n], true
}

// constGEPOffset returns the byte offset of a constant getelementptr
// expression relative to its base pointer, for the common forms emitted for
// string data: getelementptr i8, ptr @g, iN k and
// getelementptr [N x i8], ptr @g, iN 0, iN k.
func constGEPOffset(gep llvm.Value, targetData llvm.TargetData) (uint64, bool) {
	elemType := gep.GEPSourceElementType()
	numIndices := gep.OperandsCount() - 1
	var indices []uint64
	for i := 1; i <= numIndices; i++ {
		index := gep.Operand(i)
		if index.IsAConstantInt().IsNil() {
			return 0, false
		}
		v := index.SExtValue()
		if v < 0 {
			return 0, false
		}
		indices = append(indices, uint64(v))
	}
	offset := indices[0] * targetData.TypeAllocSize(elemType)
	for _, index := range indices[1:] {
		if elemType.TypeKind() != llvm.ArrayTypeKind {
			return 0, false
		}
		elemType = elemType.ElementType()
		offset += index * targetData.TypeAllocSize(elemType)
	}
	return offset, true
}

// nativeIntWidth reports whether the given integer width (in bits) is listed
// as a native integer width ("n32:64" etc) in the data layout string.
func nativeIntWidth(dataLayout string, width int) bool {
	for _, spec := range strings.Split(dataLayout, "-") {
		if !strings.HasPrefix(spec, "n") {
			continue
		}
		for _, w := range strings.Split(spec[1:], ":") {
			if w == strconv.Itoa(width) {
				return true
			}
		}
	}
	return false
}
