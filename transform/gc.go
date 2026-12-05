package transform

import (
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// MakeGCStackSlots converts all calls to runtime.trackPointer to explicit
// stores to stack slots that are scannable by the GC.
func MakeGCStackSlots(mod llvm.Module) bool {
	return makeGCStackSlots(mod, nil)
}

// MakeGCStackSlotsWithSites is MakeGCStackSlots, but every function with calls
// gets a stack object that records the current call site, for the heap profile.
func MakeGCStackSlotsWithSites(mod llvm.Module) bool {
	var sites shadowSites
	changed := makeGCStackSlots(mod, &sites)
	defineShadowTables(mod, sites.frames)
	return changed
}

func makeGCStackSlots(mod llvm.Module, sites *shadowSites) bool {
	hasGlobalRoots := makeGCGlobalRoots(mod)

	// Check whether there are allocations at all.
	alloc := mod.NamedFunction("runtime.alloc")
	if alloc.IsNil() {
		// Nothing to. Make sure all remaining bits and pieces for stack
		// chains are neutralized.
		for _, call := range getUses(mod.NamedFunction("runtime.trackPointer")) {
			call.EraseFromParentAsInstruction()
		}
		stackChainStart := mod.NamedGlobal("runtime.stackChainStart")
		if !stackChainStart.IsNil() {
			stackChainStart.SetLinkage(llvm.InternalLinkage)
			stackChainStart.SetInitializer(llvm.ConstNull(stackChainStart.GlobalValueType()))
			stackChainStart.SetGlobalConstant(true)
		}
		return hasGlobalRoots
	}

	trackPointer := mod.NamedFunction("runtime.trackPointer")
	if sites == nil && (trackPointer.IsNil() || trackPointer.FirstUse().IsNil()) {
		return hasGlobalRoots
	}

	ctx := mod.Context()
	builder := mod.NewBuilder()
	defer builder.Dispose()
	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	uintptrType := ctx.IntType(targetData.PointerSize() * 8)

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

		if readMemoryEffects(fn).onlyAccessesArgMem() {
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
	stackChainStart := mod.NamedGlobal("runtime.stackChainStart")
	if stackChainStart.IsNil() {
		// This may be reached in a weird scenario where we call runtime.alloc but the garbage collector is unreachable.
		// This can be accomplished by allocating 0 bytes.
		// There is no point in tracking anything.
		for _, use := range getUses(trackPointer) {
			use.EraseFromParentAsInstruction()
		}
		return hasGlobalRoots
	}
	stackChainStart.SetLinkage(llvm.InternalLinkage)
	stackChainStartType := stackChainStart.GlobalValueType()
	stackChainStart.SetInitializer(llvm.ConstNull(stackChainStartType))

	// The header is the parent object, the number of slots and, with sites, the
	// current call site.
	header := []llvm.Type{stackChainStartType, uintptrType}
	if sites != nil {
		header = append(header, uintptrType)
	}
	stackObjects := map[llvm.Value]llvm.Value{}
	stackObjectTypes := map[llvm.Value]llvm.Type{}

	// createStackObject pushes a stack object on entry to fn and pops it on
	// return, and stores each pointer into its slot once it is created.
	createStackObject := func(fn llvm.Value, pointers []llvm.Value) {
		var returns []llvm.Value
		for bb := range llvmutil.BasicBlocks(fn) {
			for inst := range llvmutil.Instructions(bb) {
				if inst.InstructionOpcode() == llvm.Ret {
					returns = append(returns, inst)
				}
			}
		}

		// Determine the type of the required stack slot.
		fields := append([]llvm.Type(nil), header...)
		for _, ptr := range pointers {
			fields = append(fields, ptr.Type())
		}
		stackObjectType := ctx.StructType(fields, false)

		// Create the stack object at the function entry.
		builder.SetInsertPointBefore(fn.EntryBasicBlock().FirstInstruction())
		stackObject := builder.CreateAlloca(stackObjectType, "gc.stackobject")
		initialStackObject := llvm.ConstNull(stackObjectType)
		numSlots := (targetData.TypeAllocSize(stackObjectType) - uint64(targetData.PointerSize())*uint64(len(header))) / uint64(targetData.ABITypeAlignment(uintptrType))
		numSlotsValue := llvm.ConstInt(uintptrType, numSlots, false)
		initialStackObject = builder.CreateInsertValue(initialStackObject, numSlotsValue, 1, "")
		builder.CreateStore(initialStackObject, stackObject)

		// Update stack start. With sites, compiler glue is left out of the
		// chain, as asyncify may run its entry again on a rewind.
		link := sites == nil || fn.Subprogram().C != nil
		var parent llvm.Value
		if link {
			parent = builder.CreateLoad(stackChainStartType, stackChainStart, "")
			gep := builder.CreateGEP(stackObjectType, stackObject, []llvm.Value{
				llvm.ConstInt(ctx.Int32Type(), 0, false),
				llvm.ConstInt(ctx.Int32Type(), 0, false),
			}, "")
			builder.CreateStore(parent, gep)
			builder.CreateStore(stackObject, stackChainStart)
		}

		// Do a store to the stack object after each new pointer that is created.
		for i, ptr := range pointers {
			// Insert the store after the pointer value is created.
			insertionPoint := llvm.NextInstruction(ptr)
			for !insertionPoint.IsAPHINode().IsNil() {
				// PHI nodes are required to be at the start of the block.
				// Insert after the last PHI node.
				insertionPoint = llvm.NextInstruction(insertionPoint)
			}
			builder.SetInsertPointBefore(insertionPoint)

			// Extract a pointer to the appropriate section of the stack object.
			gep := builder.CreateGEP(stackObjectType, stackObject, []llvm.Value{
				llvm.ConstInt(ctx.Int32Type(), 0, false),
				llvm.ConstInt(ctx.Int32Type(), uint64(len(header)+i), false),
			}, "")

			// Store the pointer into the stack slot.
			builder.CreateStore(ptr, gep)
		}

		// Make sure this stack object is popped from the linked list of stack
		// objects at return.
		for _, ret := range returns {
			if !link {
				break
			}
			// Check for any tail calls at this return.
			prev := llvm.PrevInstruction(ret)
			if !prev.IsNil() && !prev.IsABitCastInst().IsNil() {
				// A bitcast can appear before a tail call, so skip backwards more.
				prev = llvm.PrevInstruction(prev)
			}
			if !prev.IsNil() && !prev.IsACallInst().IsNil() {
				// This is no longer a tail call.
				prev.SetTailCall(false)
			}
			builder.SetInsertPointBefore(ret)
			builder.CreateStore(parent, stackChainStart)
		}
		stackObjects[fn] = stackObject
		stackObjectTypes[fn] = stackObjectType
	}

	// Iterate until runtime.trackPointer has no uses left.
	for !trackPointer.IsNil() && !trackPointer.FirstUse().IsNil() {
		use := trackPointer.FirstUse()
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
		for bb := range llvmutil.BasicBlocks(fn) {
			for inst := range llvmutil.Instructions(bb) {
				if inst.InstructionOpcode() == llvm.Call && inst.CalledValue() == trackPointer {
					calls = append(calls, inst)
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
		createStackObject(fn, pointers)
	}

	if sites != nil {
		addCallSites(mod, sites, builder, stackChainStart, stackObjects, stackObjectTypes, createStackObject)
	}

	return true
}

func makeGCGlobalRoots(mod llvm.Module) bool {
	rootCount := mod.NamedFunction("runtime.gcGlobalRootCount")
	rootAt := mod.NamedFunction("runtime.gcGlobalRoot")
	rootSize := mod.NamedFunction("runtime.gcGlobalRootSize")
	rootValues := mod.NamedFunction("runtime.gcGlobalRootValues")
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
	var roots []gcGlobalRootRange
	for global := range llvmutil.Globals(mod) {
		if strings.HasPrefix(global.Name(), "llvm.") ||
			global.IsGlobalConstant() ||
			global.Initializer().IsNil() ||
			!typeHasPointers(global.GlobalValueType()) {
			continue
		}
		roots = appendGCGlobalRootRanges(roots, global, global.GlobalValueType(), targetData, ctx.Int8Type(), uintptrType)
	}

	ptrType := rootAt.GlobalValueType().ReturnType()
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

// gcGlobalRootRange is a contiguous range of pointer slots.
// It never includes padding or non-pointer fields.
type gcGlobalRootRange struct {
	address llvm.Value
	size    uint64
}

func appendGCGlobalRootRanges(roots []gcGlobalRootRange, global llvm.Value, typ llvm.Type, targetData llvm.TargetData, i8Type, uintptrType llvm.Type) []gcGlobalRootRange {
	var offsets []uint64
	offsets = appendGCGlobalRootOffsets(offsets, typ, targetData, 0)
	if len(offsets) == 0 {
		return roots
	}

	pointerSize := uint64(targetData.PointerSize())
	rangeStart := offsets[0]
	rangeEnd := rangeStart + pointerSize
	for _, offset := range offsets[1:] {
		if offset == rangeEnd {
			rangeEnd += pointerSize
			continue
		}
		roots = appendGCGlobalRootRange(roots, global, rangeStart, rangeEnd-rangeStart, i8Type, uintptrType)
		rangeStart = offset
		rangeEnd = offset + pointerSize
	}
	return appendGCGlobalRootRange(roots, global, rangeStart, rangeEnd-rangeStart, i8Type, uintptrType)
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

// These panic helpers only return while a panic unwinds, which does not allocate
// before the deferred calls run, so calling them does not need stack slots.
var unwindOnlyPanics = map[string]bool{
	"runtime.blockingPanic":            true,
	"runtime.chanMakePanic":            true,
	"runtime.divideByZeroPanic":        true,
	"runtime.lookupPanic":              true,
	"runtime.negativeShiftPanic":       true,
	"runtime.nilMapPanic":              true,
	"runtime.nilPanic":                 true,
	"runtime.slicePanic":               true,
	"runtime.sliceToArrayPointerPanic": true,
	"runtime.unsafeSlicePanic":         true,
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
