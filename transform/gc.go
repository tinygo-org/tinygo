package transform

import (
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// MakeGCStackSlots converts all calls to runtime.trackPointer to explicit
// stores to stack slots that are scannable by the GC.
func MakeGCStackSlots(mod llvm.Module) bool {
	hasGlobalRoots := makeGCGlobalRoots(mod)

	// Check whether there are allocations at all.
	alloc := mod.NamedFunction("runtime.alloc")
	if alloc.IsNil() {
		// Nothing to. Make sure all remaining bits and pieces for stack
		// chains are neutralized.
		for _, call := range getUses(mod.NamedFunction("runtime.trackPointer")) {
			call.EraseFromParentAsInstruction()
		}
		stackObjects := mod.NamedGlobal("runtime.gcStackObjects")
		if !stackObjects.IsNil() {
			stackObjects.SetLinkage(llvm.InternalLinkage)
			stackObjects.SetInitializer(llvm.ConstNull(stackObjects.GlobalValueType()))
			stackObjects.SetGlobalConstant(true)
		}
		return hasGlobalRoots
	}

	trackPointer := mod.NamedFunction("runtime.trackPointer")
	if trackPointer.IsNil() || trackPointer.FirstUse().IsNil() {
		return hasGlobalRoots
	}

	ctx := mod.Context()
	builder := mod.NewBuilder()
	defer builder.Dispose()

	// All functions that call runtime.alloc needs stack objects.
	trackFuncs := map[llvm.Value]struct{}{}
	markParentFunctions(trackFuncs, alloc)

	// External functions may indirectly suspend the goroutine or perform a heap allocation.
	// Their callers should get stack objects.
	for fn := range llvmutil.Functions(mod) {
		if _, ok := trackFuncs[fn]; ok {
			continue // already found
		}
		if !fn.FirstBasicBlock().IsNil() {
			// This is not an external function.
			continue
		}
		if fn == trackPointer {
			// Manually exclude trackPointer.
			continue
		}

		if readMemoryEffects(fn).onlyAccessesArgMem() && !isWasmImport(fn) {
			// This does not access non-argument memory.
			// Exclude it.
			continue
		}

		// The callers need stack objects.
		markParentFunctions(trackFuncs, fn)
	}

	// Look at all other functions to see whether they contain function pointer
	// calls.
	// This takes less than 5ms for ~100kB of WebAssembly but would perhaps be
	// faster when written in C++ (to avoid the CGo overhead).
	for fn := range llvmutil.Functions(mod) {
		if _, ok := trackFuncs[fn]; ok {
			continue // already found
		}

	scanBody:
		for bb := range llvmutil.BasicBlocks(fn) {
			for call := range llvmutil.Instructions(bb) {
				if call.IsACallInst().IsNil() {
					continue // only looking at calls
				}
				called := call.CalledValue()
				if !called.IsAFunction().IsNil() {
					continue // only looking for function pointers
				}
				trackFuncs[fn] = struct{}{}
				markParentFunctions(trackFuncs, fn)
				break scanBody
			}
		}
	}

	// Collect some variables used below in the loop.
	stackObjects := mod.NamedGlobal("runtime.gcStackObjects")
	if stackObjects.IsNil() {
		// This may be reached in a weird scenario where we call runtime.alloc but the garbage collector is unreachable.
		// This can be accomplished by allocating 0 bytes.
		// There is no point in tracking anything.
		for _, use := range getUses(trackPointer) {
			use.EraseFromParentAsInstruction()
		}
		return hasGlobalRoots
	}
	stackObjects.SetLinkage(llvm.InternalLinkage)
	stackObjects.SetInitializer(llvm.ConstNull(stackObjects.GlobalValueType()))
	ptrType := llvm.PointerType(ctx.Int8Type(), 0)

	// An alloca whose address is stored in a global is not promoted.
	escaped := map[llvm.Value]bool{}
	escape := func(ptr llvm.Value) {
		for _, alloca := range pointerBases(ptr) {
			if !isAlloca(alloca) || escaped[alloca] {
				continue
			}
			escaped[alloca] = true
			before := llvm.NextInstruction(alloca)
			for isAlloca(before) {
				before = llvm.NextInstruction(before)
			}
			builder.SetInsertPointBefore(before)
			builder.CreateStore(alloca, stackObjects).SetVolatile(true)
		}
	}
	keepPointersInMemory(mod, escape, trackFuncs)

	// isSafePoint reports whether a garbage collection can happen during a
	// call. It is the per-call form of the test used for trackFuncs above.
	isSafePoint := func(call llvm.Value) bool {
		callee := call.CalledValue()
		if callee.IsAFunction().IsNil() {
			return true // function pointer
		}
		if callee == alloc {
			return true
		}
		if unwindOnlyPanics[callee.Name()] {
			return false
		}
		if _, ok := trackFuncs[callee]; ok {
			return true
		}
		if callee.FirstBasicBlock().IsNil() && callee != trackPointer {
			return !readMemoryEffects(callee).onlyAccessesArgMem() || isWasmImport(callee)
		}
		return false
	}

	// Iterate until runtime.trackPointer has no uses left.
	for use := trackPointer.FirstUse(); !use.IsNil(); use = trackPointer.FirstUse() {
		// Pick the first use of runtime.trackPointer.
		call := use.User()
		if call.IsACallInst().IsNil() {
			panic("expected runtime.trackPointer use to be a call")
		}

		// Pick the parent function.
		fn := call.InstructionParent().Parent()

		if _, ok := trackFuncs[fn]; !ok {
			// This function nor any of the functions it calls (recursively)
			// allocate anything from the heap, so it will not trigger a garbage
			// collection cycle. Thus, it does not need to track local pointer
			// values.
			// This is a useful optimization but not as big as you might guess,
			// as described above (it avoids stack objects for ~12% of
			// functions).
			call.EraseFromParentAsInstruction()
			continue
		}

		// Find all calls to runtime.trackPointer in this function.
		var calls []llvm.Value
		var safePoints []llvm.Value
		for bb := range llvmutil.BasicBlocks(fn) {
			for inst := range llvmutil.Instructions(bb) {
				if inst.InstructionOpcode() != llvm.Call {
					continue
				}
				if inst.CalledValue() == trackPointer {
					calls = append(calls, inst)
				} else if isSafePoint(inst) {
					safePoints = append(safePoints, inst)
				}
			}
		}

		// Determine what to do with each call.
		var pointers []llvm.Value
		rooted := make(map[llvm.Value]struct{}, len(calls))
		var cyclicPHIs []llvm.Value
		for _, call := range calls {
			ptr := call.Operand(0)
			call.EraseFromParentAsInstruction()

			// Some trivial optimizations.
			if ptr.IsAInstruction().IsNil() {
				continue
			}
			if _, ok := rooted[ptr]; ok {
				continue
			}
			switch ptr.InstructionOpcode() {
			case llvm.GetElementPtr:
				// Check for all zero offsets.
				// Sometimes LLVM rewrites bitcasts to zero-index GEPs, and we still need to track the GEP.
				n := ptr.OperandsCount()
				var hasOffset bool
				for i := 1; i < n; i++ {
					offset := ptr.Operand(i)
					if offset.IsAConstantInt().IsNil() || offset.ZExtValue() != 0 {
						hasOffset = true
						break
					}
				}

				if hasOffset {
					// These values do not create new values: the values already
					// existed locally in this function so must have been tracked
					// already.
					continue
				}
			case llvm.PHI:
				// A phi gets a slot of its own because its value can change,
				// so tracking an input instead is not enough. A phi that can
				// be re-evaluated has its slot overwritten on the way round
				// and so only roots the value the current iteration selected,
				// so remember it and give its inputs slots below.
				if ptr.InstructionParent().InCycle() {
					cyclicPHIs = append(cyclicPHIs, ptr)
				}
			case llvm.ExtractValue, llvm.BitCast:
				// These instructions do not create new values, but their
				// original value may not be tracked. So keep tracking them for
				// now.
				// With more analysis, it should be possible to optimize a
				// significant chunk of these away.
			case llvm.Call, llvm.Load, llvm.IntToPtr:
				// These create new values so must be stored locally. But
				// perhaps some of these can be fused when they actually refer
				// to the same value.
			default:
				// Ambiguous. These instructions are uncommon, but perhaps could
				// be optimized if needed.
			}

			if ptr := stripPointerCasts(ptr); !ptr.IsAAllocaInst().IsNil() {
				// Allocas don't need to be tracked because they are allocated
				// on the C stack which is scanned separately.
				continue
			}
			rooted[ptr] = struct{}{}
			pointers = append(pointers, ptr)
		}

		// Give every input of a tracked phi that can repeat a slot of its own.
		// SimplifyCFG may have merged the trackPointer calls of two unrelated
		// pointers into a single call on this phi, leaving whichever pointer
		// the phi did not select unrooted while it is still live.
		//
		// Inputs are followed only through phis that can themselves repeat.
		// A merge that runs at most once stores its slot once and never
		// overwrites it, so that slot continues to root the selected value
		// for the rest of the frame.
		//
		// Inputs are not screened by the non-zero-offset GEP rule the loop
		// above applies, so an interior pointer whose base is already tracked
		// can pick up a slot of its own. That is another slot rather than
		// another root, so it is left alone for now.
		if len(cyclicPHIs) != 0 {
			expanded := make(map[llvm.Value]struct{}, len(cyclicPHIs))
			worklist := append([]llvm.Value(nil), cyclicPHIs...)
			for len(worklist) != 0 {
				phi := worklist[len(worklist)-1]
				worklist = worklist[:len(worklist)-1]
				if _, ok := expanded[phi]; ok {
					// Phis can be cyclic, so only expand each one once.
					continue
				}
				expanded[phi] = struct{}{}
				for i := 0; i < phi.IncomingCount(); i++ {
					incoming := phi.IncomingValue(i)
					if incoming.IsAInstruction().IsNil() {
						// Constants and arguments cannot be given a slot here.
						continue
					}
					if incoming.InstructionOpcode() == llvm.PHI && incoming.InstructionParent().InCycle() {
						worklist = append(worklist, incoming)
					}
					if stripped := stripPointerCasts(incoming); !stripped.IsAAllocaInst().IsNil() {
						// Allocas live on the C stack, which is scanned separately.
						continue
					}
					if _, ok := rooted[incoming]; ok {
						continue
					}
					rooted[incoming] = struct{}{}
					pointers = append(pointers, incoming)
				}
			}
		}

		if len(pointers) == 0 {
			// This function does not need to keep track of stack pointers.
			continue
		}

		layout := planGCFrame(fn, pointers, builder, ptrType, isSafePoint)
		for _, alloca := range layout.keep {
			escape(alloca)
		}
		if layout.numSlots == 0 {
			// No pointer is live across a point where the GC can run.
			continue
		}

		// Storing the address in a global makes the slots escape, so LLVM keeps
		// their stores. It is volatile so that a store inlined later can't kill it.
		stackObjectType := llvm.ArrayType(ptrType, layout.numSlots)
		builder.SetInsertPointBefore(fn.EntryBasicBlock().FirstInstruction())
		stackObject := builder.CreateAlloca(stackObjectType, "gc.stackobject")
		builder.SetInsertPointBefore(layout.escapeBefore)
		builder.CreateStore(stackObject, stackObjects).SetVolatile(true)

		for _, store := range append(layout.clears, layout.stores...) {
			value := store.root
			if value.IsNil() {
				value = llvm.ConstNull(ptrType)
			}
			builder.SetInsertPointBefore(store.before)
			for _, index := range store.path {
				value = builder.CreateExtractValue(value, index, "")
			}
			gep := builder.CreateGEP(stackObjectType, stackObject, []llvm.Value{
				llvm.ConstInt(ctx.Int32Type(), 0, false),
				llvm.ConstInt(ctx.Int32Type(), uint64(store.slot), false),
			}, "")
			builder.CreateStore(value, gep)
		}

		// A tail call promises not to touch the caller's allocas.
		for _, call := range safePoints {
			call.SetTailCall(false)
		}
	}

	return true
}

// keepPointersInMemory deals with LTO, which runs after this pass and may
// move pointers from stack memory, which the GC scans, to registers.
func keepPointersInMemory(mod llvm.Module, escape func(ptr llvm.Value), trackFuncs map[llvm.Value]struct{}) {
	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	ptrSize := uint64(targetData.PointerSize())
	readonly := llvm.AttributeKindID("readonly")
	readnone := llvm.AttributeKindID("readnone")

	for fn := range trackFuncs {
		for bb := range llvmutil.BasicBlocks(fn) {
			for inst := range llvmutil.Instructions(bb) {
				switch {
				case inst.IsACallInst().IsNil():
				case isMemTransfer(inst):
					// Copied pointers are not values that can get a slot.
					size := inst.Operand(2)
					if size.IsAConstantInt().IsNil() || size.ZExtValue() >= ptrSize {
						for _, alloca := range pointerBases(inst.Operand(0)) {
							if isAlloca(alloca) && allocaMayHoldPointers(alloca) {
								escape(alloca)
							}
						}
					}
				case inst.IsAIntrinsicInst().IsNil():
					// A callee that is inlined later may store pointers that
					// have no slot here, such as its own parameters.
					callee := inst.CalledValue()
					isFunction := !callee.IsAFunction().IsNil()
					if isFunction && callee.FirstBasicBlock().IsNil() {
						continue
					}
					for i := 0; i < inst.OperandsCount()-1; i++ {
						arg := inst.Operand(i)
						if arg.Type().TypeKind() != llvm.PointerTypeKind {
							continue
						}
						if isFunction && i < callee.ParamsCount() &&
							(!callee.GetEnumAttributeAtIndex(i+1, readonly).IsNil() ||
								!callee.GetEnumAttributeAtIndex(i+1, readnone).IsNil()) {
							continue
						}
						escape(arg)
					}
				}
			}
		}
	}
}

// isMemTransfer reports whether inst is a call to llvm.memcpy or llvm.memmove.
func isMemTransfer(inst llvm.Value) bool {
	if inst.IsACallInst().IsNil() {
		return false
	}
	callee := inst.CalledValue()
	if callee.IsAFunction().IsNil() {
		return false
	}
	name := callee.Name()
	return strings.HasPrefix(name, "llvm.memcpy.") || strings.HasPrefix(name, "llvm.memmove.")
}

// allocaMayHoldPointers reports whether pointers may be read from an alloca.
// The alloca type does not tell, as heap to stack conversion makes byte arrays.
func allocaMayHoldPointers(alloca llvm.Value) bool {
	work := []llvm.Value{alloca}
	for len(work) != 0 {
		ptr := work[len(work)-1]
		work = work[:len(work)-1]
		for user := range llvmutil.Uses(ptr) {
			switch {
			case !user.IsAGetElementPtrInst().IsNil(), !user.IsABitCastInst().IsNil():
				work = append(work, user)
			case !user.IsALoadInst().IsNil():
				if typeHasPointers(user.Type()) {
					return true
				}
			case !user.IsAStoreInst().IsNil():
				if user.Operand(0) == ptr || typeHasPointers(user.Operand(0).Type()) {
					return true
				}
			case isMemTransfer(user):
				if user.Operand(1) == ptr {
					return true
				}
			case !user.IsAIntrinsicInst().IsNil():
				// Such as llvm.memset and lifetime markers.
				if user.IsAMemIntrinsic().IsNil() && !strings.HasPrefix(user.CalledValue().Name(), "llvm.lifetime.") {
					return true
				}
			default:
				return true
			}
		}
	}
	return false
}

// minBitmapSavings is the number of entries that bitmaps must remove.
const minBitmapSavings = 4

func makeGCGlobalRoots(mod llvm.Module) bool {
	rootCount := mod.NamedFunction("runtime.gcGlobalRootCount")
	rootAt := mod.NamedFunction("runtime.gcGlobalRoot")
	rootSize := mod.NamedFunction("runtime.gcGlobalRootSize")
	rootValues := mod.NamedFunction("runtime.gcGlobalRootValues")
	hasBitmaps := mod.NamedFunction("runtime.gcGlobalRootHasBitmaps")
	if rootCount.IsNil() || rootAt.IsNil() || rootSize.IsNil() ||
		!rootCount.FirstBasicBlock().IsNil() ||
		!rootAt.FirstBasicBlock().IsNil() ||
		!rootSize.FirstBasicBlock().IsNil() {
		return false
	}
	if !rootValues.IsNil() && !rootValues.FirstBasicBlock().IsNil() {
		return false
	}

	ctx := mod.Context()
	uintptrType := rootCount.GlobalValueType().ReturnType()
	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	ptrType := rootAt.GlobalValueType().ReturnType()
	findRoots := func(useBitmaps bool) (roots []gcGlobalRootRange) {
		for global := range llvmutil.Globals(mod) {
			if strings.HasPrefix(global.Name(), "llvm.") ||
				global.IsGlobalConstant() ||
				global.Initializer().IsNil() ||
				!typeHasPointers(global.GlobalValueType()) {
				continue
			}
			roots = appendGCGlobalRootRanges(roots, global, global.GlobalValueType(), targetData, ctx.Int8Type(), uintptrType, useBitmaps)
		}
		return roots
	}
	roots := findRoots(false)
	// The low bit of a size marks a bitmap, which has one bit per aligned word.
	if !hasBitmaps.IsNil() && targetData.ABITypeAlignment(ptrType) == targetData.PointerSize() {
		// The code to read bitmaps is larger than a few entries.
		if bitmapRoots := findRoots(true); len(roots)-len(bitmapRoots) >= minBitmapSavings {
			roots = bitmapRoots
		}
	}

	rootType := ctx.StructType([]llvm.Type{ptrType, uintptrType}, false)
	rootInitializers := make([]llvm.Value, len(roots))
	for i, root := range roots {
		rootInitializers[i] = llvm.ConstNamedStruct(rootType, []llvm.Value{
			root.address,
			llvm.ConstInt(uintptrType, root.size, false),
		})
	}
	rootArrayType := llvm.ArrayType(rootType, len(roots))
	rootArray := llvm.AddGlobal(mod, rootArrayType, "runtime.gcGlobalRoots")
	rootArray.SetInitializer(llvm.ConstArray(rootType, rootInitializers))
	rootArray.SetGlobalConstant(true)
	rootArray.SetLinkage(llvm.InternalLinkage)

	builder := mod.NewBuilder()
	defer builder.Dispose()

	if !hasBitmaps.IsNil() {
		var bitmaps uint64
		for _, root := range roots {
			bitmaps |= root.size & 1
		}
		builder.SetInsertPointAtEnd(ctx.AddBasicBlock(hasBitmaps, "entry"))
		builder.CreateRet(llvm.ConstInt(hasBitmaps.GlobalValueType().ReturnType(), bitmaps, false))
	}

	entry := ctx.AddBasicBlock(rootCount, "entry")
	builder.SetInsertPointAtEnd(entry)
	builder.CreateRet(llvm.ConstInt(rootCount.GlobalValueType().ReturnType(), uint64(len(roots)), false))

	entry = ctx.AddBasicBlock(rootAt, "entry")
	builder.SetInsertPointAtEnd(entry)
	index := rootAt.FirstParam()
	root := builder.CreateInBoundsGEP(rootArrayType, rootArray, []llvm.Value{
		llvm.ConstInt(ctx.Int32Type(), 0, false),
		index,
	}, "")
	addr := builder.CreateStructGEP(rootType, root, 0, "")
	builder.CreateRet(builder.CreateLoad(ptrType, addr, ""))

	entry = ctx.AddBasicBlock(rootSize, "entry")
	builder.SetInsertPointAtEnd(entry)
	index = rootSize.FirstParam()
	root = builder.CreateInBoundsGEP(rootArrayType, rootArray, []llvm.Value{
		llvm.ConstInt(ctx.Int32Type(), 0, false),
		index,
	}, "")
	size := builder.CreateStructGEP(rootType, root, 1, "")
	builder.CreateRet(builder.CreateLoad(uintptrType, size, ""))

	if !rootValues.IsNil() {
		pointerSize := uint64(targetData.PointerSize())
		var rootValueCount uint64
		for _, root := range roots {
			rootValueCount += root.size / pointerSize
		}
		rootValueArray := llvm.AddGlobal(mod, llvm.ArrayType(uintptrType, int(rootValueCount)), "runtime.gcGlobalRootValueArray")
		rootValueArray.SetInitializer(llvm.ConstNull(rootValueArray.GlobalValueType()))
		rootValueArray.SetLinkage(llvm.InternalLinkage)

		entry = ctx.AddBasicBlock(rootValues, "entry")
		builder.SetInsertPointAtEnd(entry)
		builder.CreateRet(rootValueArray)
	}

	return true
}

// gcGlobalRootRange is a contiguous range of pointer slots, or a bitmap of the
// pointer slots at address if the low bit of size is set.
type gcGlobalRootRange struct {
	address llvm.Value
	size    uint64
}

func appendGCGlobalRootRanges(roots []gcGlobalRootRange, global llvm.Value, typ llvm.Type, targetData llvm.TargetData, i8Type, uintptrType llvm.Type, useBitmaps bool) []gcGlobalRootRange {
	var offsets []uint64
	offsets = appendGCGlobalRootOffsets(offsets, typ, targetData, 0)
	if len(offsets) == 0 {
		return roots
	}

	pointerSize := uint64(targetData.PointerSize())
	for len(offsets) != 0 {
		start := offsets[0]
		n := 1
		for n < len(offsets) && offsets[n] == start+uint64(n)*pointerSize {
			n++
		}
		size := uint64(n) * pointerSize
		if useBitmaps {
			// Use a bitmap if it covers more pointers than the contiguous range.
			var bitmap uint64
			covered := 0
			for _, offset := range offsets {
				bit := (offset-start)/pointerSize + 1
				if bit >= pointerSize*8 {
					break
				}
				bitmap |= 1 << bit
				covered++
			}
			if covered > n {
				n = covered
				size = bitmap | 1
			}
		}
		roots = appendGCGlobalRootRange(roots, global, start, size, i8Type, uintptrType)
		offsets = offsets[n:]
	}
	return roots
}

func appendGCGlobalRootRange(roots []gcGlobalRootRange, global llvm.Value, offset, size uint64, i8Type, uintptrType llvm.Type) []gcGlobalRootRange {
	address := global
	if offset != 0 {
		address = llvm.ConstGEP(i8Type, global, []llvm.Value{
			llvm.ConstInt(uintptrType, offset, false),
		})
	}
	return append(roots, gcGlobalRootRange{address: address, size: size})
}

func appendGCGlobalRootOffsets(offsets []uint64, typ llvm.Type, targetData llvm.TargetData, baseOffset uint64) []uint64 {
	switch typ.TypeKind() {
	case llvm.PointerTypeKind:
		return append(offsets, baseOffset)
	case llvm.StructTypeKind:
		for i, fieldType := range typ.StructElementTypes() {
			if typeHasPointers(fieldType) {
				fieldOffset := targetData.ElementOffset(typ, i)
				offsets = appendGCGlobalRootOffsets(offsets, fieldType, targetData, baseOffset+fieldOffset)
			}
		}
	case llvm.ArrayTypeKind:
		elemType := typ.ElementType()
		if typeHasPointers(elemType) {
			elemSize := targetData.TypeAllocSize(elemType)
			for i := 0; i < typ.ArrayLength(); i++ {
				offsets = appendGCGlobalRootOffsets(offsets, elemType, targetData, baseOffset+uint64(i)*elemSize)
			}
		}
	}
	return offsets
}

// These panic helpers either do not return or return only during a panic unwind.
// That path is //go:noheap, so calls to them need no stack slots.
var unwindOnlyPanics = map[string]bool{
	"runtime.chanMakePanic":            true,
	"runtime.divideByZeroPanic":        true,
	"runtime.lookupPanic":              true,
	"runtime.negativeShiftPanic":       true,
	"runtime.nilMapPanic":              true,
	"runtime.nilPanic":                 true,
	"runtime.runtimePanicAt":           true,
	"runtime.slicePanic":               true,
	"runtime.sliceToArrayPointerPanic": true,
	"runtime.unsafeSlicePanic":         true,
}

// isWasmImport reports whether fn is a host import. The host can call back
// into exported Go functions, so its memory attributes don't rule out a GC.
func isWasmImport(fn llvm.Value) bool {
	return !fn.GetStringAttributeAtIndex(-1, "wasm-import-module").IsNil()
}

// markParentFunctions traverses all parent function calls (recursively) and
// adds them to the set of marked functions. It only considers function calls:
// any other uses of such a function is ignored.
func markParentFunctions(marked map[llvm.Value]struct{}, fn llvm.Value) {
	worklist := []llvm.Value{fn}
	for len(worklist) != 0 {
		fn := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		if unwindOnlyPanics[fn.Name()] {
			continue
		}
		for use := range llvmutil.Uses(fn) {
			if use.IsACallInst().IsNil() || use.CalledValue() != fn {
				// Not the parent function.
				continue
			}
			parent := use.InstructionParent().Parent()
			if _, ok := marked[parent]; !ok {
				marked[parent] = struct{}{}
				worklist = append(worklist, parent)
			}
		}
	}
}
