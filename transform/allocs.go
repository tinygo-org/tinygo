package transform

// This file implements an escape analysis pass. It looks for calls to
// runtime.alloc and replaces these calls with a stack allocation if the
// allocated value does not escape. It uses the LLVM nocapture flag for
// interprocedural escape analysis.

import (
	"bufio"
	"fmt"
	"go/token"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// OptimizeAllocs tries to replace heap allocations with stack allocations
// whenever possible. It relies on the LLVM 'nocapture' flag for interprocedural
// escape analysis, and within a function looks whether an allocation can escape
// to the heap.
// If printAllocs is non-nil, it indicates the regexp of functions for which a
// heap allocation explanation should be printed (why the object can't be stack
// allocated). If smallBuffers is set, allocations of unknown size can use a small
// stack buffer.
func OptimizeAllocs(mod llvm.Module, printAllocs *regexp.Regexp, maxStackAlloc uint64, smallBuffers bool, logger func(token.Position, string)) {
	// Find allocator functions.
	var allocators []llvm.Value
	for _, name := range []string{"runtime.alloc", "runtime.alloc_noheap"} {
		allocator := mod.NamedFunction(name)
		if !allocator.IsNil() {
			allocators = append(allocators, allocator)
		}
	}
	if len(allocators) == 0 {
		// nothing to optimize
		return
	}

	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	ctx := mod.Context()
	builder := mod.NewBuilder()
	defer builder.Dispose()

	// Determine the maximum alignment on this platform.
	complex128Type := ctx.StructType([]llvm.Type{ctx.DoubleType(), ctx.DoubleType()}, false)
	maxAlign := int64(targetData.ABITypeAlignment(complex128Type))

	// Compiler storage for aggregates that used to be SSA values is not
	// limited by maxStackAlloc. See createIndirectStorage.
	noStackCapKind := ctx.MDKindID("tinygo.nostackcap")

	// Find all allocator calls.
	var heapallocs []llvm.Value
	for _, allocator := range allocators {
		heapallocs = append(heapallocs, getUses(allocator)...)
	}

	for _, heapalloc := range heapallocs {
		logAllocs := printAllocs != nil
		report := func(reason string) {
			reportHeapAlloc(heapalloc, reason, printAllocs, logger)
		}
		if heapalloc.Operand(0).IsAConstantInt().IsNil() {
			// A variable size can use a small stack buffer when it fits.
			if !(smallBuffers && useSmallBufferForAlloc(mod, builder, heapalloc, targetData, maxAlign)) && logAllocs {
				report("size is not constant")
			}
			continue
		}

		size := heapalloc.Operand(0).ZExtValue()
		noStackCap := !heapalloc.Metadata(noStackCapKind).IsNil()
		if size > maxStackAlloc && !noStackCap {
			// The maximum size for a stack allocation.
			if logAllocs {
				report(fmt.Sprintf("object size %d exceeds maximum stack allocation size %d", size, maxStackAlloc))
			}
			continue
		}

		if size == 0 {
			// If the size is 0, the pointer is allowed to alias other
			// zero-sized pointers. Use the pointer to the global that would
			// also be returned by runtime.alloc.
			zeroSizedAlloc := mod.NamedGlobal("runtime.zeroSizedAlloc")
			if !zeroSizedAlloc.IsNil() {
				heapalloc.ReplaceAllUsesWith(zeroSizedAlloc)
				heapalloc.EraseFromParentAsInstruction()
			}
			continue
		}

		if at := valueEscapesAt(heapalloc, targetData); !at.IsNil() {
			if logAllocs {
				atPos := getPosition(at)
				msg := "escapes at unknown line"
				if atPos.Line != 0 {
					msg = fmt.Sprintf("escapes at %s:%d", atPos.Filename, atPos.Line)
				}
				report(msg)
			}
			continue
		}
		// The pointer value does not escape.

		// Determine the appropriate alignment of the alloca.
		attr := heapalloc.GetCallSiteEnumAttribute(0, llvm.AttributeKindID("align"))
		alignment := int(maxAlign)
		if !attr.IsNil() {
			// 'align' return value attribute is set, so use it.
			// This is basically always the case, but to be sure we'll default
			// to maxAlign if it isn't.
			alignment = int(attr.GetEnumValue())
		}
		// The heap returns at least word aligned memory, even for small objects.
		// Code such as subtle.xorBytes and reflectlite pointer tags relies on it.
		alignment = max(alignment, targetData.PointerSize())

		// Insert alloca in the entry block. Do it here so that mem2reg can
		// promote it to a SSA value.
		fn := heapalloc.InstructionParent().Parent()
		builder.SetInsertPointBefore(fn.EntryBasicBlock().FirstInstruction())
		allocaType := llvm.ArrayType(mod.Context().Int8Type(), int(size))
		alloca := builder.CreateAlloca(allocaType, "stackalloc")
		alloca.SetAlignment(alignment)

		// Mark the lifetime of compiler temporaries so their stack slots can be shared.
		var lastUse llvm.Value
		allocaSize := llvm.ConstInt(ctx.Int64Type(), size, false)
		if noStackCap {
			lastUse = lastUseInBlock(heapalloc)
		}

		// Zero the allocation inside the block where the value was originally allocated.
		builder.SetInsertPointBefore(heapalloc)
		if !lastUse.IsNil() {
			llvmutil.EmitLifetimeStart(builder, mod, alloca, allocaSize)
		}
		if noStackCap {
			// An aggregate zero store gets split into one store per byte.
			uintptrType := ctx.IntType(targetData.PointerSize() * 8)
			memset := llvmutil.GetMemsetFunc(mod, uintptrType)
			builder.CreateCall(memset.GlobalValueType(), memset, []llvm.Value{
				alloca,
				llvm.ConstInt(ctx.Int8Type(), 0, false),
				llvm.ConstInt(uintptrType, size, false),
				llvm.ConstInt(ctx.Int1Type(), 0, false),
			}, "")
		} else {
			zero := llvm.ConstNull(alloca.AllocatedType())
			store := builder.CreateStore(zero, alloca)
			store.SetAlignment(alignment)
		}

		// Replace heap alloc with stack alloc.
		heapalloc.ReplaceAllUsesWith(alloca)
		heapalloc.EraseFromParentAsInstruction()

		if !lastUse.IsNil() {
			builder.SetInsertPointBefore(llvm.NextInstruction(lastUse))
			llvmutil.EmitLifetimeEnd(builder, mod, alloca, allocaSize)
		}
	}
}

// lastUseInBlock returns the last instruction using ptr or a value derived
// from it, if all uses are later in the same block. Otherwise it returns nil.
func lastUseInBlock(ptr llvm.Value) llvm.Value {
	block := ptr.InstructionParent()
	users := make(map[llvm.Value]struct{})
	work := []llvm.Value{ptr}
	for len(work) > 0 {
		v := work[len(work)-1]
		work = work[:len(work)-1]
		for user := range llvmutil.Uses(v) {
			if user.IsAInstruction().IsNil() || user.InstructionParent() != block || !user.IsAPHINode().IsNil() {
				return llvm.Value{}
			}
			if _, seen := users[user]; seen {
				continue
			}
			users[user] = struct{}{}
			switch user.InstructionOpcode() {
			case llvm.Load:
			case llvm.Store:
				if user.Operand(0) == v {
					// The pointer is used again through the stored copy.
					return llvm.Value{}
				}
			case llvm.Call:
				if typeHasPointers(user.Type()) && callMayReturnArg(user, v) {
					work = append(work, user)
				}
			default:
				if typeHasPointers(user.Type()) {
					// The result may alias ptr, for example through a select.
					work = append(work, user)
				}
			}
		}
	}
	var last llvm.Value
	for inst := llvm.NextInstruction(ptr); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
		if _, ok := users[inst]; ok {
			delete(users, inst)
			last = inst
		}
	}
	if len(users) != 0 || last.IsNil() || llvm.NextInstruction(last).IsNil() {
		// Some use comes before the allocation or ends the block.
		return llvm.Value{}
	}
	return last
}

// callMayReturnArg reports whether call may return arg or a pointer derived
// from it. A captures(none) parameter can only be returned if marked returned.
func callMayReturnArg(call, arg llvm.Value) bool {
	called := call.CalledValue()
	if called.IsAFunction().IsNil() {
		return true
	}
	kindNoCapture := llvm.AttributeKindID(llvmutil.NoCaptureAttrName())
	kindReturned := llvm.AttributeKindID("returned")
	for i := 0; i < call.OperandsCount()-1; i++ {
		if call.Operand(i) != arg {
			continue
		}
		if i >= called.ParamsCount() || !called.GetEnumAttributeAtIndex(i+1, kindReturned).IsNil() {
			return true
		}
		if !llvmutil.CapturesAtMostNullness(called.GetEnumAttributeAtIndex(i+1, kindNoCapture)) {
			return true
		}
	}
	return false
}

// reportHeapAlloc logs a heap allocation if its function matches the regexp.
// An allocation inside a runtime function is also logged at the calls to that
// function from other packages, so for example append is reported at its line.
func reportHeapAlloc(heapalloc llvm.Value, reason string, re *regexp.Regexp, logger func(token.Position, string)) {
	fn := heapalloc.InstructionParent().Parent()
	if re.MatchString(fn.Name()) {
		logger(getPosition(heapalloc), reason)
	}
	if !strings.HasPrefix(fn.Name(), "runtime.") {
		return
	}
	visited := map[llvm.Value]struct{}{fn: {}}
	work := []llvm.Value{fn}
	for len(work) > 0 {
		callee := work[len(work)-1]
		work = work[:len(work)-1]
		for call := range llvmutil.Uses(callee) {
			if call.IsACallInst().IsNil() || call.CalledValue() != callee {
				continue
			}
			caller := call.InstructionParent().Parent()
			if strings.HasPrefix(caller.Name(), "runtime.") {
				if _, ok := visited[caller]; !ok {
					visited[caller] = struct{}{}
					work = append(work, caller)
				}
			} else if re.MatchString(caller.Name()) {
				logger(getPosition(call), fmt.Sprintf("%s, allocated in %s", reason, fn.Name()))
			}
		}
	}
}

// FormatAllocReason renders the heap allocation in a human-readable format.
func FormatAllocReason(pos token.Position, reason string) string {
	return fmt.Sprintf("%s: object allocated on the heap: %s", pos.String(), reason)
}

// FormatAllocCover renders the heap allocation in the go coverage tool format.
func FormatAllocCover(pos token.Position) string {
	if pos.Filename == "" || pos.Line <= 0 {
		return "" // no position info; a blank line would corrupt the profile
	}
	// Highlight the whole line: column 1 to one past the last byte (the end
	// column is exclusive, so add 1 to the line length).
	endCol := max(lineLengthAt(pos.Filename, pos.Line), 1) + 1
	return fmt.Sprintf("%s:%d.1,%d.%d 1 0", pos.Filename, pos.Line, pos.Line, endCol)
}

// valueEscapesAt returns the instruction where the given value may escape and a
// nil llvm.Value if it definitely doesn't. The value must be an instruction.
func valueEscapesAt(value llvm.Value, targetData llvm.TargetData) llvm.Value {
	return newEscapeAnalysis(value, targetData).valueEscapesAt(value, false).escapeAt
}

// newEscapeAnalysis returns an analysis for the given instruction.
func newEscapeAnalysis(value llvm.Value, targetData llvm.TargetData) *escapeAnalysis {
	return &escapeAnalysis{
		targetData: targetData,
		visiting:   make(map[llvm.Value]visit),
		results:    make(map[escapeKey]escapeResult),
		raw:        make(map[llvm.Value]byteRange),
		slots:      make(map[llvm.Value]*slotState),
		skipped:    make(map[llvm.Value][]skippedCall),
		cutAt:      noCut,
		originFn:   value.InstructionParent().Parent(),
		// An allocation that runs more than once per call reuses its stack
		// slot, so older objects must not stay reachable through a PHI.
		originInCycle: value.InstructionParent().InCycle(),
	}
}

type escapeKey struct {
	value       llvm.Value
	allowReturn bool
}

type escapeAnalysis struct {
	visiting map[llvm.Value]visit
	results  map[escapeKey]escapeResult

	originFn      llvm.Value
	originInCycle bool

	// depth counts the callee parameters that are being followed.
	depth int

	// pathLen is the number of values on the current path.
	pathLen int

	// cutAt is the lowest path position of a PHI that was reached again
	// while it was still being checked, in the values checked since the
	// current value was reached. It is noCut if there was none.
	cutAt int

	// raw holds values read back from a slot, and values built from them,
	// with the bytes of the value that can hold the pointer.
	raw map[llvm.Value]byteRange

	// slots holds the slots that are being checked right now.
	slots map[llvm.Value]*slotState

	// assumed counts the stores that relied on a slot check still in progress.
	assumed int

	// skipped holds the recursive calls whose parameter was being checked,
	// by parameter. Their results are followed when that check is done.
	skipped map[llvm.Value][]skippedCall

	targetData llvm.TargetData
}

// noCut is the value of escapeAnalysis.cutAt when no PHI was reached again.
const noCut = math.MaxInt

// visit records where a value that is being checked was reached.
type visit struct {
	depth int // escapeAnalysis.depth at the time
	pos   int // position on the current path
}

// skippedCall is a recursive call that was not followed into.
type skippedCall struct {
	call  llvm.Value
	depth int  // escapeAnalysis.depth at the call
	raw   bool // the argument was raw
}

// slotState is the state of one slot check in progress.
type slotState struct {
	stored byteRange // bytes of the slot that can hold the pointer
	grew   bool      // stored grew, so the loads must be checked again
	depth  int       // escapeAnalysis.depth at the time
}

// byteRange is a range of byte offsets. The end is exclusive.
type byteRange struct{ lo, hi int64 }

// allBytes is used when an offset is not known.
var allBytes = byteRange{math.MinInt64, math.MaxInt64}

func (r byteRange) empty() bool { return r.lo >= r.hi }

func (r byteRange) union(o byteRange) byteRange {
	if r.empty() {
		return o
	}
	if o.empty() {
		return r
	}
	return byteRange{min(r.lo, o.lo), max(r.hi, o.hi)}
}

func (r byteRange) overlap(o byteRange) (byteRange, bool) {
	lo, hi := max(r.lo, o.lo), min(r.hi, o.hi)
	return byteRange{lo, hi}, lo < hi
}

// rawBytes returns which bytes of v can hold the pointer in a part that does
// not have a pointer type. It reports false when there are none.
func (a *escapeAnalysis) rawBytes(v llvm.Value) (byteRange, bool) {
	if r, ok := a.raw[v]; ok {
		return r, true
	}
	return allBytes, !typeHasPointers(v.Type())
}

// markRaw records that bytes r of v can hold the pointer. Results cached for
// a smaller range are dropped.
func (a *escapeAnalysis) markRaw(v llvm.Value, r byteRange) {
	if old, ok := a.raw[v]; ok {
		if old.lo <= r.lo && r.hi <= old.hi {
			return
		}
		r = byteRange{min(old.lo, r.lo), max(old.hi, r.hi)}
	}
	a.raw[v] = r
	delete(a.results, escapeKey{v, false})
	delete(a.results, escapeKey{v, true})
}

// markPlain records that v can hold the pointer in its parts of pointer type.
// A value that is not raw already does.
func (a *escapeAnalysis) markPlain(v llvm.Value) {
	a.markPlainBytes(v, a.ptrBytes(v.Type()))
}

// markPlainBytes is like markPlain for the parts of pointer type in bytes r.
func (a *escapeAnalysis) markPlainBytes(v llvm.Value, r byteRange) {
	if _, ok := a.raw[v]; ok && !r.empty() {
		a.markRaw(v, r)
	}
}

// markReturned records which bytes of call can hold the pointer after a check
// of the callee that returned it.
func (a *escapeAnalysis) markReturned(call llvm.Value, raw bool, result escapeResult) {
	switch {
	case raw:
		a.markRaw(call, allBytes)
	case result.returnedRaw.empty():
		a.markPlain(call)
	case result.returnedPlain:
		a.markRaw(call, result.returnedRaw.union(a.ptrBytes(call.Type())))
	default:
		a.markRaw(call, result.returnedRaw)
	}
}

// ptrBytes returns the bytes that the parts of pointer type take up in typ.
func (a *escapeAnalysis) ptrBytes(typ llvm.Type) byteRange {
	switch typ.TypeKind() {
	case llvm.PointerTypeKind:
		return byteRange{0, int64(a.targetData.TypeStoreSize(typ))}
	case llvm.StructTypeKind:
		var r byteRange
		for i, elem := range typ.StructElementTypes() {
			if e := a.ptrBytes(elem); !e.empty() {
				offset := int64(a.targetData.ElementOffset(typ, i))
				r = r.union(byteRange{offset + e.lo, offset + e.hi})
			}
		}
		return r
	case llvm.ArrayTypeKind:
		e := a.ptrBytes(typ.ElementType())
		if typ.ArrayLength() == 0 || e.empty() {
			return byteRange{}
		}
		last := int64(typ.ArrayLength()-1) * int64(a.targetData.TypeAllocSize(typ.ElementType()))
		return byteRange{e.lo, last + e.hi}
	}
	return byteRange{}
}

// gepOffset returns the constant byte offset that gep adds to its base pointer.
func (a *escapeAnalysis) gepOffset(gep llvm.Value) (int64, bool) {
	typ := gep.GEPSourceElementType()
	var offset int64
	for i := 1; i < gep.OperandsCount(); i++ {
		index := gep.Operand(i)
		if index.IsAConstantInt().IsNil() {
			return 0, false
		}
		n := index.SExtValue()
		switch {
		case i == 1:
			offset += n * int64(a.targetData.TypeAllocSize(typ))
		case typ.TypeKind() == llvm.StructTypeKind:
			offset += int64(a.targetData.ElementOffset(typ, int(n)))
			typ = typ.StructElementTypes()[n]
		case typ.TypeKind() == llvm.ArrayTypeKind:
			typ = typ.ElementType()
			offset += n * int64(a.targetData.TypeAllocSize(typ))
		default:
			return 0, false
		}
	}
	return offset, true
}

// fieldBytes returns the bytes that the element at indices takes up in typ.
func (a *escapeAnalysis) fieldBytes(typ llvm.Type, indices []uint32) byteRange {
	var offset int64
	for _, n := range indices {
		if typ.TypeKind() == llvm.StructTypeKind {
			offset += int64(a.targetData.ElementOffset(typ, int(n)))
			typ = typ.StructElementTypes()[n]
		} else {
			typ = typ.ElementType()
			offset += int64(n) * int64(a.targetData.TypeAllocSize(typ))
		}
	}
	return byteRange{offset, offset + int64(a.targetData.TypeStoreSize(typ))}
}

// storedBytes returns the bytes of slot that store writes.
func (a *escapeAnalysis) storedBytes(store, slot llvm.Value) byteRange {
	var offset int64
	for ptr := store.Operand(1); ptr != slot; ptr = ptr.Operand(0) {
		if ptr.IsAGetElementPtrInst().IsNil() {
			return allBytes
		}
		n, ok := a.gepOffset(ptr)
		if !ok {
			return allBytes
		}
		offset += n
	}
	return byteRange{offset, offset + int64(a.targetData.TypeStoreSize(store.Operand(0).Type()))}
}

type escapeResult struct {
	escapeAt llvm.Value

	// returned is separate from escapeAt because values can flow to a return
	// through aggregate operations. LLVM can mark a scalar returned parameter,
	// but a slice data pointer returned inside {ptr, len, cap} is only visible
	// after walking insertvalue/ret uses in the callee.
	returned bool

	// returnedPlain is set when a value that is not raw was returned.
	returnedPlain bool

	// returnedRaw holds the bytes of the returned value that can hold the
	// pointer in a part that does not have a pointer type. Empty if none.
	returnedRaw byteRange
}

func (r *escapeResult) merge(other escapeResult) bool {
	if !other.escapeAt.IsNil() {
		r.escapeAt = other.escapeAt
		return false
	}
	r.returned = r.returned || other.returned
	r.returnedRaw = r.returnedRaw.union(other.returnedRaw)
	r.returnedPlain = r.returnedPlain || other.returnedPlain
	return true
}

func (a *escapeAnalysis) valueEscapesAt(value llvm.Value, allowReturn bool) (result escapeResult) {
	if v, ok := a.visiting[value]; ok {
		if !value.IsAPHINode().IsNil() && v.depth == a.depth {
			// A value flowing around a loop back into the same PHI. The
			// first visit already checks every use of the PHI. This only
			// holds in the same call: a recursive call that reaches the PHI
			// again returns to a different place, which the first visit
			// does not check.
			a.cutAt = min(a.cutAt, v.pos)
			return escapeResult{}
		}
		// Recursive call graph while following returned parameters. Treat this
		// as escaping to keep the analysis conservative and bounded.
		return escapeResult{escapeAt: value}
	}
	key := escapeKey{value, allowReturn}
	// Only results that do not escape are ever reused, since any escape ends
	// the analysis.
	if result, ok := a.results[key]; ok {
		return result
	}
	pos := a.pathLen
	a.pathLen++
	a.visiting[value] = visit{depth: a.depth, pos: pos}
	outerCut := a.cutAt
	a.cutAt = noCut
	assumed := a.assumed
	defer func() {
		delete(a.visiting, value)
		a.pathLen--
		// A result that stopped at a PHI above this value, which is still
		// being checked, misses what that PHI reaches, such as a return. It
		// is only right for this path, so don't reuse it. A stop at this
		// value or at a PHI below it is complete, because the first visit of
		// that PHI checked all its uses. A result that relied on a slot check
		// in progress is not complete either.
		if a.cutAt >= pos && a.assumed == assumed {
			a.results[key] = result
		}
		a.cutAt = min(outerCut, a.cutAt)
	}()

	for {
		// A PHI reached again can get more raw bytes while its uses are
		// checked. The uses checked before that must be checked again.
		before, wasRaw := a.raw[value]
		if !a.checkUses(value, allowReturn, &result) {
			return result
		}
		if after, isRaw := a.raw[value]; isRaw == wasRaw && after == before {
			return result
		}
	}
}

// checkUses checks every use of value and merges the results into result.
// It reports false when value escapes.
func (a *escapeAnalysis) checkUses(value llvm.Value, allowReturn bool, result *escapeResult) bool {
	for use := range llvmutil.Uses(value) {
		if use.IsAInstruction().IsNil() {
			panic("expected instruction use")
		}
		switch use.InstructionOpcode() {
		case llvm.GetElementPtr:
			if !result.merge(a.valueEscapesAt(use, allowReturn)) {
				return false
			}
		case llvm.PHI:
			// A PHI in another function runs once per call of the allocating
			// function, so the object cannot be overwritten through it.
			if a.originInCycle && use.InstructionParent().Parent() == a.originFn &&
				use.InstructionParent().InCycle() {
				*result = escapeResult{escapeAt: use}
				return false
			}
			fallthrough
		case llvm.BitCast, llvm.Select:
			if _, raw := a.rawBytes(value); raw {
				a.markRaw(use, allBytes)
			} else {
				a.markPlain(use)
			}
			if !result.merge(a.valueEscapesAt(use, allowReturn)) {
				return false
			}
		case llvm.InsertValue:
			if r, raw := a.rawBytes(value); raw {
				var part byteRange
				if use.Operand(0) == value {
					part = r
				}
				if use.Operand(1) == value {
					// Move the bytes to where the element goes.
					field := a.fieldBytes(use.Type(), use.Indices())
					if r != allBytes {
						field = byteRange{field.lo + r.lo, field.lo + r.hi}
					}
					part = part.union(field)
				}
				a.markRaw(use, part)
			} else {
				if use.Operand(0) == value {
					a.markPlain(use)
				}
				if use.Operand(1) == value {
					field := a.fieldBytes(use.Type(), use.Indices())
					e := a.ptrBytes(value.Type())
					a.markPlainBytes(use, byteRange{field.lo + e.lo, field.lo + e.hi})
				}
			}
			if !result.merge(a.valueEscapesAt(use, allowReturn)) {
				return false
			}
		case llvm.ExtractValue:
			if r, raw := a.rawBytes(value); raw {
				// Only follow elements that share bytes with the pointer.
				field := a.fieldBytes(value.Type(), use.Indices())
				part, ok := r.overlap(field)
				if !ok {
					break
				}
				a.markRaw(use, byteRange{part.lo - field.lo, part.hi - field.lo})
			} else if !typeHasPointers(use.Type()) {
				break
			} else {
				a.markPlain(use)
			}
			if !result.merge(a.valueEscapesAt(use, allowReturn)) {
				return false
			}
		case llvm.Load:
			// Load does not escape.
		case llvm.AtomicRMW, llvm.AtomicCmpXchg:
			// Like Load and Store, only the address operand does not escape.
			for i := 1; i < use.OperandsCount(); i++ {
				if use.Operand(i) == value {
					*result = escapeResult{escapeAt: use}
					return false
				}
			}
		case llvm.Store:
			// Store only escapes when the value is stored to, not when the
			// value is stored into another value.
			if use.Operand(0) == value {
				// A store into a local object is fine if the object and the
				// values loaded from it do not escape. Not done in loops, where
				// the slot can hold an older object, unless nothing loads from
				// the slot.
				slot := localSlot(use)
				if !slot.IsNil() && isWriteOnlyAlloca(slot) {
					break
				}
				if !slot.IsNil() && !a.originInCycle {
					if !result.merge(a.slotEscapesAt(slot, a.storedBytes(use, slot), allowReturn)) {
						return false
					}
					break
				}
				*result = escapeResult{escapeAt: use}
				return false
			}
		case llvm.Call:
			if !result.merge(a.callValueEscapesAt(use, value, allowReturn)) {
				return false
			}
		case llvm.ICmp:
			// Comparing pointers don't let the pointer escape.
			// This is often a compiler-inserted nil check.
		case llvm.PtrToInt:
			if !intOnlyComparedOrPrinted(use, make(map[llvm.Value]bool)) {
				*result = escapeResult{escapeAt: use}
				return false
			}
		case llvm.Ret:
			if !allowReturn || use.Operand(0) != value {
				*result = escapeResult{escapeAt: use}
				return false
			}
			result.returned = true
			if r, raw := a.rawBytes(value); raw {
				result.returnedRaw = result.returnedRaw.union(r)
			} else {
				result.returnedPlain = true
			}
		default:
			// Unknown instruction, might escape.
			*result = escapeResult{escapeAt: use}
			return false
		}
	}

	// Checked all uses, and none let the pointer value escape.
	return true
}

// intOnlyComparedOrPrinted returns whether the integer only flows through integer
// operations into icmp or runtime print calls, so it never becomes a pointer again.
func intOnlyComparedOrPrinted(value llvm.Value, seen map[llvm.Value]bool) bool {
	if seen[value] {
		return true
	}
	seen[value] = true
	for use := range llvmutil.Uses(value) {
		if use.IsAInstruction().IsNil() {
			return false
		}
		switch use.InstructionOpcode() {
		case llvm.Trunc, llvm.ZExt, llvm.SExt, llvm.And, llvm.Or, llvm.Xor,
			llvm.Shl, llvm.LShr, llvm.AShr, llvm.Add, llvm.Sub, llvm.Mul,
			llvm.UDiv, llvm.SDiv, llvm.URem, llvm.SRem:
			if !intOnlyComparedOrPrinted(use, seen) {
				return false
			}
		case llvm.ICmp:
		case llvm.Call:
			fn := use.CalledValue()
			if fn.IsAFunction().IsNil() || !strings.HasPrefix(fn.Name(), "runtime.print") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// localSlot returns the alloca or heap allocation that store writes into, if it
// is in the same function. Otherwise it returns nil.
func localSlot(store llvm.Value) llvm.Value {
	slot := store.Operand(1).UnderlyingObject()
	if slot.IsAInstruction().IsNil() || slot.InstructionParent().Parent() != store.InstructionParent().Parent() {
		return llvm.Value{}
	}
	if !slot.IsAAllocaInst().IsNil() {
		return slot
	}
	if !slot.IsACallInst().IsNil() {
		switch slot.CalledValue().Name() {
		case "runtime.alloc", "runtime.alloc_noheap":
			return slot
		}
	}
	return llvm.Value{}
}

// isWriteOnlyAlloca reports whether slot is an alloca that the code only stores
// into, such as a stack slot that only debug records describe.
func isWriteOnlyAlloca(slot llvm.Value) bool {
	if slot.IsAAllocaInst().IsNil() {
		return false
	}
	var writeOnly func(ptr llvm.Value) bool
	writeOnly = func(ptr llvm.Value) bool {
		for use := range llvmutil.Uses(ptr) {
			switch use.InstructionOpcode() {
			case llvm.GetElementPtr:
				if !writeOnly(use) {
					return false
				}
			case llvm.Store:
				if use.Operand(0) == ptr {
					return false
				}
			case llvm.Call:
				if !isLifetimeOrMemsetOf(use, ptr) {
					return false
				}
			default:
				return false
			}
		}
		return true
	}
	return writeOnly(slot)
}

// slotEscapesAt reports whether a value stored in the given bytes of slot can
// escape. The slot must stay local and loads of those bytes must not escape.
func (a *escapeAnalysis) slotEscapesAt(slot llvm.Value, stored byteRange, allowReturn bool) escapeResult {
	if _, ok := a.visiting[slot]; ok {
		return escapeResult{escapeAt: slot}
	}
	if state, ok := a.slots[slot]; ok {
		if state.depth != a.depth {
			// A recursive call stores into its own copy of the slot, and its
			// loads return to a place the check in progress does not follow.
			return escapeResult{escapeAt: slot}
		}
		// A value read from the slot is stored back into it. The check in
		// progress covers these bytes too, and runs again if they are new.
		if stored.lo < state.stored.lo || stored.hi > state.stored.hi {
			state.stored = byteRange{min(state.stored.lo, stored.lo), max(state.stored.hi, stored.hi)}
			state.grew = true
		}
		a.assumed++
		return escapeResult{}
	}
	state := &slotState{stored: stored, depth: a.depth}
	a.slots[slot] = state
	defer delete(a.slots, slot)

	// offset is the position of ptr in the slot, if known.
	var check func(ptr llvm.Value, offset int64, known bool) escapeResult
	check = func(ptr llvm.Value, offset int64, known bool) escapeResult {
		var res escapeResult
		for use := range llvmutil.Uses(ptr) {
			switch use.InstructionOpcode() {
			case llvm.GetElementPtr:
				n, ok := a.gepOffset(use)
				if !res.merge(check(use, offset+n, known && ok)) {
					return res
				}
			case llvm.Store:
				if use.Operand(0) == ptr {
					return escapeResult{escapeAt: use}
				}
			case llvm.Load:
				// Follow loads of any type that read the stored bytes. InstCombine
				// can turn a small copy into an integer load and store.
				part := allBytes
				if known {
					loaded := byteRange{offset, offset + int64(a.targetData.TypeStoreSize(use.Type()))}
					overlap, ok := state.stored.overlap(loaded)
					if !ok {
						continue
					}
					if state.stored != allBytes {
						part = byteRange{overlap.lo - offset, overlap.hi - offset}
					}
				}
				a.markRaw(use, part)
				if !res.merge(a.valueEscapesAt(use, allowReturn)) {
					return res
				}
			case llvm.Call:
				// Lifetime markers and zeroing do not read the slot.
				if !isLifetimeOrMemsetOf(use, ptr) {
					return escapeResult{escapeAt: use}
				}
			default:
				return escapeResult{escapeAt: use}
			}
		}
		return res
	}
	for {
		state.grew = false
		res := check(slot, 0, true)
		if !res.escapeAt.IsNil() || !state.grew {
			return res
		}
	}
}

// isLifetimeOrMemsetOf reports whether call is a lifetime marker for ptr or a
// memset that only uses ptr as its destination.
func isLifetimeOrMemsetOf(call, ptr llvm.Value) bool {
	callee := call.CalledValue()
	if callee.IsAFunction().IsNil() {
		return false
	}
	name := callee.Name()
	if strings.HasPrefix(name, "llvm.lifetime.") {
		return true
	}
	if !strings.HasPrefix(name, "llvm.memset.") || call.Operand(0) != ptr {
		return false
	}
	for i := 1; i < call.OperandsCount()-1; i++ {
		if call.Operand(i) == ptr {
			return false
		}
	}
	return true
}

// callValueEscapesAt returns whether value escapes through this call. It also
// handles calls that return value unchanged, as long as the called function does
// not otherwise capture the parameter and the returned alias does not escape.
func (a *escapeAnalysis) callValueEscapesAt(call, value llvm.Value, allowReturn bool) escapeResult {
	called := call.CalledValue()
	if called.IsAFunction().IsNil() {
		return escapeResult{escapeAt: call}
	}
	kindNoCapture := llvm.AttributeKindID(llvmutil.NoCaptureAttrName())
	kindReturned := llvm.AttributeKindID("returned")
	matched := false
	var result escapeResult
	for i := 0; i < called.ParamsCount(); i++ {
		if call.Operand(i) != value {
			continue
		}
		matched = true
		index := i + 1 // param attributes start at 1
		nocapture := llvmutil.CapturesAtMostNullness(called.GetEnumAttributeAtIndex(index, kindNoCapture))
		returnedParam := !called.GetEnumAttributeAtIndex(index, kindReturned).IsNil()
		if returnedParam {
			result.returned = true
			result.returnedPlain = true
		}
		if nocapture {
			continue
		}
		if called.IsDeclaration() {
			return escapeResult{escapeAt: call}
		}
		param := called.Param(i)
		r, raw := a.rawBytes(value)
		if _, recursive := a.visiting[param]; recursive && !typeHasPointers(call.Type()) && a.rawCovered(param, r, raw) {
			// valueEscapesAt is already checking this parameter's other uses.
			// The result can hold the pointer, so followSkipped checks it.
			a.skipped[param] = append(a.skipped[param], skippedCall{call, a.depth, raw})
			a.assumed++
			continue
		}
		if raw {
			a.markRaw(param, allBytes)
		} else {
			a.markPlain(param)
		}
		a.depth++
		paramResult := a.valueEscapesAt(param, true)
		paramResult = a.followSkipped(param, paramResult)
		a.depth--
		if !result.merge(paramResult) {
			return result
		}
	}
	for i := called.ParamsCount(); i < call.OperandsCount(); i++ {
		if call.Operand(i) == value {
			return escapeResult{escapeAt: call}
		}
	}
	if !matched {
		return escapeResult{}
	}
	if result.returned {
		_, raw := a.rawBytes(value)
		a.markReturned(call, raw, result)
		return a.valueEscapesAt(call, allowReturn)
	}
	return escapeResult{}
}

// followSkipped follows the results of the recursive calls skipped while
// param was checked, until result stops changing.
func (a *escapeAnalysis) followSkipped(param llvm.Value, result escapeResult) escapeResult {
	calls := a.skipped[param]
	delete(a.skipped, param)
	if !result.escapeAt.IsNil() || !result.returned || len(calls) == 0 {
		return result
	}
	for {
		before := result
		for _, c := range calls {
			a.markReturned(c.call, c.raw, result)
			depth := a.depth
			a.depth = c.depth
			res := a.valueEscapesAt(c.call, true)
			a.depth = depth
			if !result.merge(res) {
				return result
			}
		}
		if result == before {
			return result
		}
	}
}

// rawCovered reports whether the check of v already follows bytes r, when
// raw is set.
func (a *escapeAnalysis) rawCovered(v llvm.Value, r byteRange, raw bool) bool {
	if !raw {
		return true
	}
	have, ok := a.rawBytes(v)
	return ok && have.lo <= r.lo && r.hi <= have.hi
}

func lineLengthAt(filename string, lineNumber int) int {
	f, err := os.Open(filename)
	if err != nil {
		return 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	line := 1
	for scanner.Scan() {
		if line == lineNumber {
			return len(scanner.Text())
		}
		line++
	}
	return 0
}
