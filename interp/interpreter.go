package interp

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// DefaultMaxInterpBlockEntries is the default maximum number of times a single
// basic block may be entered during interpretation of one function call. This
// limits how far the interpreter will unroll or evaluate loops before deferring
// the init function to runtime.
const DefaultMaxInterpBlockEntries = 4096

func (r *runner) run(fn *function, params []value, parentMem *memoryView, frames []value) (value, *memoryView, *Error) {
	r.depth++
	blockBase := len(r.blockCounts)
	defer func() {
		r.depth--
		r.blockCounts = r.blockCounts[:blockBase]
	}()
	mem := &memoryView{r: r, parent: parentMem}
	mem.attributes = mem.attributes.Merge(fn.attributes)
	frames = slices.Grow(frames, len(fn.locals))[:len(fn.locals)] // make room for this call's slots; a reallocation copies nothing
	locals, frames := frames, frames[len(fn.locals):]             // take this call's slots from the head, keep the free space after them for children
	clear(locals)                                                 // these slots may hold values from an earlier sibling
	r.callsExecuted++

	// Parameters are considered a kind of local values.
	for i, param := range params {
		locals[i] = param
	}

	// Track what blocks have run instructions at runtime.
	// This is used to prevent unrolling.
	var runtimeBlocks map[int]struct{}

	// Track how many times each basic block has been entered, to detect
	// loops that are too expensive to evaluate at compile time.
	r.blockCounts = append(r.blockCounts, make([]uint32, len(fn.blocks))...)

	// Start with the first basic block. Branch instructions set currentBB.
	currentBB := 0
	lastBB := -1 // last basic block is undefined, only defined after a branch
	var operands []value
	startRTInsts := len(mem.instructions)
blocks:
	for {
		bb := fn.blocks[currentBB]

		// Check whether this block has been entered too many times,
		// which indicates an expensive loop that should be deferred
		// to runtime.
		r.blockCounts[blockBase+currentBB]++
		if r.maxLoopIterations > 0 && int(r.blockCounts[blockBase+currentBB]) > r.maxLoopIterations {
			return nil, mem, r.rollbackAt(bb.instructions[0], "loop ran too many iterations")
		}

		if len(mem.instructions) != startRTInsts {
			if _, ok := runtimeBlocks[lastBB]; ok {
				// This loop has been unrolled.
				// Avoid doing this, as it can result in a large amount of extra machine code.
				// This currently uses the branch from the last block, as there is no available information to give a better location.
				lastBBInsts := fn.blocks[lastBB].instructions
				return nil, mem, r.rollbackAt(lastBBInsts[len(lastBBInsts)-1], "loop unrolled")
			}

			// Flag the last block as having run stuff at runtime.
			if runtimeBlocks == nil {
				runtimeBlocks = make(map[int]struct{})
			}
			runtimeBlocks[lastBB] = struct{}{}

			// Reset the block-start runtime instructions counter.
			startRTInsts = len(mem.instructions)
		}

		if err := r.resolvePHIs(fn, bb, lastBB, locals); err != nil {
			return nil, mem, err
		}

		for _, inst := range bb.instructions {
			if inst.unsupportedInt {
				return nil, mem, r.rollbackAt(inst, "integer wider than 64 bits")
			}
			if evaluateDeferCheckpoint(fn, inst, locals) {
				continue
			}
			var ok bool
			var err *Error
			operands, ok, err = r.resolveOperands(fn, inst, locals, operands[:0])
			if err != nil {
				return nil, mem, err
			}
			if !ok {
				if err := r.runAtRuntime(fn, inst, locals, mem); err != nil {
					return nil, mem, err
				}
				continue
			}
			if inst.branch {
				nextBB, err := r.evaluateBranch(inst, operands)
				if err != nil {
					return nil, mem, err
				}
				lastBB, currentBB = currentBB, nextBB
				continue blocks
			}
			switch inst.opcode {
			case llvm.Ret:
				result, err := r.evaluateReturn(fn, inst, operands, mem)
				return result, mem, err
			case llvm.Switch:
				nextBB, err := r.evaluateSwitch(inst, operands)
				if err != nil {
					return nil, mem, err
				}
				lastBB, currentBB = currentBB, nextBB
				continue blocks
			case llvm.Select:
				if err := r.evaluateSelect(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.Call:
				if err := r.evaluateCall(fn, inst, operands, locals, mem, frames); err != nil {
					return nil, mem, err
				}
			case llvm.Load, llvm.Store, llvm.AtomicRMW, llvm.AtomicCmpXchg:
				if err := r.evaluateMemory(fn, inst, operands, locals, mem); err != nil {
					return nil, mem, err
				}
			case llvm.Alloca:
				r.evaluateAlloca(inst, operands, locals)
			case llvm.GetElementPtr:
				if err := r.evaluateGEP(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.BitCast, llvm.IntToPtr, llvm.PtrToInt, llvmutil.PtrToAddr:
				if err := r.evaluateBitCast(fn, inst, operands, locals, mem); err != nil {
					return nil, mem, err
				}
			case llvm.SExt, llvm.ZExt, llvm.Trunc:
				if err := r.evaluateIntResize(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.SIToFP, llvm.UIToFP:
				if err := r.evaluateIntToFloat(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.ExtractValue:
				if err := r.evaluateExtractValue(fn, inst, operands, locals, mem); err != nil {
					return nil, mem, err
				}
			case llvm.InsertValue:
				if err := r.evaluateInsertValue(fn, inst, operands, locals, mem); err != nil {
					return nil, mem, err
				}
			case llvm.ICmp:
				if err := r.evaluateICmp(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.FCmp:
				if err := r.evaluateFCmp(inst, operands, locals); err != nil {
					return nil, mem, err
				}
			case llvm.Add, llvm.Sub, llvm.Mul, llvm.UDiv, llvm.SDiv, llvm.URem, llvm.SRem, llvm.Shl, llvm.LShr, llvm.AShr, llvm.And, llvm.Or, llvm.Xor:
				if err := r.evaluateBinOp(fn, inst, operands, locals, mem); err != nil {
					return nil, mem, err
				}
			default:
				if r.debug {
					r.debugf("%s", inst.String())
				}
				return nil, mem, r.rollbackAt(inst, "unsupported instruction: "+opcodeName(inst.llvmInst))
			}
		}
		return nil, mem, r.errorAt(bb.instructions[len(bb.instructions)-1], errors.New("interp: reached end of basic block without terminator"))
	}
}

// resolveOperands appends the operand values of inst to operands. It returns
// false if an operand has no value at compile time.
func (r *runner) resolveOperands(fn *function, inst instruction, locals []value, operands []value) ([]value, bool, *Error) {
	if inst.opcode == llvm.PHI {
		return operands, true, nil
	}
	for _, v := range inst.operands {
		if v, ok := v.(localValue); ok {
			index, ok := fn.locals[v.value]
			if !ok {
				// This is a localValue that is not local to the
				// function. An example would be an inline assembly call
				// operand.
				return operands, false, nil
			}
			localVal := locals[index]
			if localVal == nil {
				// Trying to read a function-local value before it is
				// set.
				return operands, false, r.errorAt(inst, errors.New("interp: local not defined"))
			}
			if _, ok := localVal.(localValue); ok {
				// The function-local value is still just a
				// localValue (which can't be interpreted at compile
				// time). Not sure whether this ever happens in
				// practice.
				return operands, false, nil
			}
			operands = append(operands, localVal)
			continue
		}
		operands = append(operands, v)
	}
	return operands, true, nil
}

// resolvePHIs sets the PHI nodes of bb to their incoming values from lastBB.
func (r *runner) resolvePHIs(fn *function, bb *basicBlock, lastBB int, locals []value) *Error {
	// There may be PHI nodes that need to be resolved. Resolve all PHI
	// nodes before continuing with regular instructions.
	// PHI nodes need to be treated specially because they can have a
	// mutual dependency:
	//   for.loop:
	//     %a = phi i8 [ 1, %entry ], [ %b, %for.loop ]
	//     %b = phi i8 [ 3, %entry ], [ %a, %for.loop ]
	// If these PHI nodes are processed like a regular instruction, %a
	// and %b are both 3 on the second iteration of the loop because %b
	// loads the value of %a from the second iteration, while it should
	// load the value from the previous iteration. The correct behavior
	// is that these two values swap each others place on each
	// iteration.
	phiValues := r.phiValues[:0]
	phiIndices := r.phiIndices[:0]
	for _, inst := range bb.phiNodes {
		if inst.unsupportedInt {
			return r.rollbackAt(inst, "integer wider than 64 bits")
		}
		var result value
		for i := 0; i < len(inst.operands); i += 2 {
			if int(inst.operands[i].(literalValue).value.(uint32)) == lastBB {
				incoming := inst.operands[i+1]
				if local, ok := incoming.(localValue); ok {
					result = locals[fn.locals[local.value]]
				} else {
					result = incoming
				}
				break
			}
		}
		if r.debug {
			r.debugf("phi %v -> %v", inst.operands, result)
		}
		if result == nil {
			return r.errorAt(inst, errors.New("interp: could not find PHI input"))
		}
		phiValues = append(phiValues, result)
		phiIndices = append(phiIndices, inst.localIndex)
	}
	for i, value := range phiValues {
		locals[phiIndices[i]] = value
	}
	r.phiValues, r.phiIndices = phiValues, phiIndices
	return nil
}

// evaluateDeferCheckpoint evaluates inst if it is a defer checkpoint and reports
// whether it is one. It sets the value of a checkpoint that has a result in locals.
func evaluateDeferCheckpoint(fn *function, inst instruction, locals []value) bool {
	// compiler/defer.go emits these checkpoints for panic recovery.
	// A fully evaluated call cannot panic or need a runtime defer frame.
	if !fn.deferFrame.IsNil() && inst.opcode == llvm.Call {
		if inst.llvmInst == fn.deferStack {
			locals[inst.localIndex] = literalValue{uint64(0)}
			return true
		}
		called := inst.llvmInst.CalledValue()
		if inst.llvmInst.OperandsCount() >= 2 && inst.llvmInst.Operand(0) == fn.deferFrame {
			name := called.Name()
			if name == "runtime.setupDeferFrame" || name == "runtime.destroyDeferFrame" {
				return true
			}
			if attr := inst.llvmInst.GetCallSiteEnumAttribute(-1, llvm.AttributeKindID("returns_twice")); !attr.IsNil() {
				locals[inst.localIndex] = makeLiteralInt(0, inst.llvmInst.Type().IntTypeWidth())
				return true
			}
		}
	}
	return false
}

func (r *runner) evaluateBranch(inst instruction, operands []value) (int, *Error) {
	var nextBB int
	switch len(operands) {
	case 1:
		// Unconditional branch: [nextBB]
		nextBB = int(operands[0].(literalValue).value.(uint32))
	case 3:
		// Conditional branch: [cond, thenBB, elseBB]
		cond, err := operands[0].Uint(r)
		if err != nil {
			return 0, r.errorAt(inst, err)
		}
		switch cond {
		case 1: // true -> thenBB
			nextBB = int(operands[1].(literalValue).value.(uint32))
		case 0: // false -> elseBB
			nextBB = int(operands[2].(literalValue).value.(uint32))
		default:
			return 0, r.errorAt(inst, errors.New("interp: br condition must be 0 or 1"))
		}
	default:
		return 0, r.errorAt(inst, errors.New("interp: br must have 1 or 3 operands"))
	}
	if r.debug {
		r.debugf("br %v -> %v", operands, nextBB)
	}
	return nextBB, nil
}

func (r *runner) evaluateSwitch(inst instruction, operands []value) (int, *Error) {
	// Switch statement: [value, defaultLabel, case0, label0, case1, label1, ...]
	value, err := operands[0].Uint(r)
	if err != nil {
		return 0, r.errorAt(inst, err)
	}
	targetLabel := operands[1].(literalValue).value.(uint32) // default label
	// Do a lazy switch by iterating over all cases.
	for i := 2; i < len(operands); i += 2 {
		caseValue, err := operands[i].Uint(r)
		if err != nil {
			return 0, r.errorAt(inst, err)
		}
		if value == caseValue {
			targetLabel = operands[i+1].(literalValue).value.(uint32)
			break
		}
	}
	nextBB := int(targetLabel)
	if r.debug {
		r.debugf("switch %v -> %v", operands, nextBB)
	}
	return nextBB, nil
}

func (r *runner) evaluateReturn(fn *function, inst instruction, operands []value, mem *memoryView) (value, *Error) {
	if !fn.deferFrame.IsNil() && len(mem.instructions) != 0 {
		return nil, r.rollbackAt(inst, "cannot partially evaluate a function with defer")
	}
	if fn.noruntime && len(mem.instructions) != 0 {
		return nil, r.rollbackAt(inst, "cannot partially evaluate a //go:noruntime function")
	}
	if time.Since(r.start) > r.timeout {
		// Running for more than the allowed timeout; This shouldn't happen, but it does.
		// See github.com/tinygo-org/tinygo/issues/2124
		return nil, r.errorAt(fn.blocks[0].instructions[0], fmt.Errorf("interp: running for more than %s, timing out (executed calls: %d)", r.timeout, r.callsExecuted))
	}

	if len(operands) != 0 {
		if r.debug {
			r.debugf("ret %v", operands[0])
		}
		// Return instruction has a value to return.
		return operands[0], nil
	}
	if r.debug {
		r.debugf("ret")
	}
	// Return instruction doesn't return anything, it's just 'ret void'.
	return nil, nil
}

func (r *runner) evaluateMemory(fn *function, inst instruction, operands []value, locals []value, mem *memoryView) *Error {
	switch inst.opcode {
	case llvm.Load:
		// Load instruction, loading some data from the topmost memory view.
		ptr, err := operands[0].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		size := operands[1].(literalValue).value.(uint64)
		if inst.llvmInst.IsVolatile() || mem.hasExternalStore(ptr) {
			// If there could be an external store (for example, because a
			// pointer to the object was passed to a function that could not
			// be interpreted at compile time) then the load must be done at
			// runtime.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		result := mem.load(ptr, uint32(size))
		if raw, ok := result.(rawValue); ok && !r.typeHoldsPointers(inst.llvmInst.Type(), raw) {
			// The loaded type cannot hold a pointer in the result.
			result = nil
		}
		if result == nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		if r.debug {
			r.debugf("load: %v -> %v", ptr, result)
		}
		locals[inst.localIndex] = result
	case llvm.Store:
		// Store instruction. Create a new object in the memory view and
		// store to that, to make it possible to roll back this store.
		ptr, err := operands[1].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if inst.llvmInst.IsVolatile() || mem.noStoreAllowed(ptr) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		val := operands[0]
		if r.debug {
			r.debugf("store: %v %v", val, ptr)
		}
		ok := mem.store(val, ptr)
		if !ok {
			// Could not store the value, do it at runtime.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
	case llvm.AtomicRMW:
		ptr, err := operands[0].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		val := operands[1]
		size := val.len(r)
		var old value
		if !inst.llvmInst.IsVolatile() && !mem.noStoreAllowed(ptr) && (size == 1 || size == 2 || size == 4 || size == 8) {
			old = mem.load(ptr, size)
		}
		if old == nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		result, ok := r.interpretAtomicRMW(llvm.AtomicRMWBinOp(operands[2].(literalValue).value.(uint8)), old, val)
		if !ok || !mem.store(result, ptr) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		if r.debug {
			r.debugf("atomicrmw: %v -> %v", operands, old)
		}
		locals[inst.localIndex] = old
	case llvm.AtomicCmpXchg:
		ptr, err := operands[0].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		var old value
		if !inst.llvmInst.IsVolatile() && !mem.noStoreAllowed(ptr) {
			old = mem.load(ptr, operands[1].len(r))
		}
		if old == nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		equal, err := r.interpretICmp(old, operands[1], llvm.IntEQ)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if equal && !mem.store(operands[2], ptr) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		// The result is {old, success}.
		result := newRawValue(uint32(operands[3].(literalValue).value.(uint64)))
		result.write(r, 0, old.asRawValue(r))
		if equal {
			result.buf[operands[4].(literalValue).value.(uint64)] = 1
		}
		if r.debug {
			r.debugf("cmpxchg: %v -> %v", operands, result)
		}
		locals[inst.localIndex] = result
	}
	return nil
}

func (r *runner) evaluateBinOp(fn *function, inst instruction, operands []value, locals []value, mem *memoryView) *Error {
	// Integer binary operations.
	lhs := operands[0]
	rhs := operands[1]
	lhsPtr, err := lhs.asPointer(r)
	if err == nil {
		// The lhs is a pointer. This sometimes happens for particular
		// pointer tricks.
		rhsUint, rhsErr := rhs.Uint(r)
		if inst.opcode == llvm.Xor && rhsErr == nil && rhsUint == 0 {
			// Go's internal/abi.NoEscape hides a pointer as uintptr(p) ^ 0.
			// This is the identity operator, so we can return the input.
			locals[inst.localIndex] = lhs
		} else if inst.opcode == llvm.And && rhsErr == nil && rhsUint < uint64(r.objectAlign(mem, lhsPtr)) {
			// This is probably part of a pattern to get the lower bits
			// of a pointer for pointer tagging, like this:
			//     uintptr(unsafe.Pointer(t)) & 0b11
			// The object alignment clears these bits of the base address,
			// so the result is the pointer offset ANDed with the mask.
			result := uint64(lhsPtr.offset()) & rhsUint
			locals[inst.localIndex] = makeLiteralInt(result, int(lhs.len(r)*8))
		} else {
			// Catch-all for weird operations that should just be done
			// at runtime.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		return nil
	}
	if lhs.len(r) == 16 {
		result, ok, err := interpretBinOp128(r, inst.opcode, lhs, rhs)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if !ok {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		locals[inst.localIndex] = literalValue{result}
		if r.debug {
			r.debugf("%s: %v %v -> %v", instructionNameMap[inst.opcode], lhs, rhs, result)
		}
		return nil
	}
	lhsUint, rhsUint, err := r.uintOperands(lhs, rhs)
	if err != nil {
		return r.errorAt(inst, err)
	}
	var result uint64
	switch inst.opcode {
	case llvm.Add:
		result = lhsUint + rhsUint
	case llvm.Sub:
		result = lhsUint - rhsUint
	case llvm.Mul:
		result = lhsUint * rhsUint
	case llvm.UDiv:
		result = lhsUint / rhsUint
	case llvm.SDiv:
		lhsInt, rhsInt, err := r.intOperands(lhs, rhs)
		if err != nil {
			return r.errorAt(inst, err)
		}
		result = uint64(lhsInt / rhsInt)
	case llvm.URem:
		result = lhsUint % rhsUint
	case llvm.SRem:
		lhsInt, rhsInt, err := r.intOperands(lhs, rhs)
		if err != nil {
			return r.errorAt(inst, err)
		}
		result = uint64(lhsInt % rhsInt)
	case llvm.Shl:
		result = lhsUint << rhsUint
	case llvm.LShr:
		result = lhsUint >> rhsUint
	case llvm.AShr:
		lhsInt, err := lhs.Int(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		result = uint64(lhsInt >> rhsUint)
	case llvm.And:
		result = lhsUint & rhsUint
	case llvm.Or:
		result = lhsUint | rhsUint
	case llvm.Xor:
		result = lhsUint ^ rhsUint
	default:
		return r.errorAt(inst, errors.New("interp: unreachable"))
	}
	locals[inst.localIndex] = makeLiteralInt(result, int(lhs.len(r)*8))
	if r.debug {
		r.debugf("%s: %v %v -> %v", instructionNameMap[inst.opcode], lhs, rhs, result)
	}
	return nil
}

// Interpret an icmp instruction. Doesn't have side effects, only returns the
// output of the comparison.
func (r *runner) interpretICmp(lhs, rhs value, predicate llvm.IntPredicate) (bool, error) {
	switch predicate {
	case llvm.IntEQ, llvm.IntNE:
		var result bool
		lhsPointer, lhsErr := lhs.asPointer(r)
		rhsPointer, rhsErr := rhs.asPointer(r)
		if (lhsErr == nil) != (rhsErr == nil) {
			// Fast path: only one is a pointer, so they can't be equal.
			result = false
		} else if lhsErr == nil {
			// Both must be nil, so both are pointers.
			// Compare them directly.
			if lhsPointer.index() != rhsPointer.index() && (r.isAliasObject(lhsPointer) || r.isAliasObject(rhsPointer)) {
				// An alias can have the address of a different object.
				return false, errUnsupportedInst
			}
			result = lhsPointer.equal(rhsPointer)
		} else {
			// Fall back to generic comparison.
			result = lhs.asRawValue(r).equal(rhs.asRawValue(r))
		}
		if predicate == llvm.IntNE {
			result = !result
		}
		return result, nil
	case llvm.IntUGT, llvm.IntUGE, llvm.IntULT, llvm.IntULE, llvm.IntSGT, llvm.IntSGE, llvm.IntSLT, llvm.IntSLE:
		if lhs.len(r) == 16 {
			return interpretICmp128(r, lhs, rhs, predicate)
		}
	}
	switch predicate {
	case llvm.IntUGT, llvm.IntUGE, llvm.IntULT, llvm.IntULE:
		lhs, rhs, err := r.uintOperands(lhs, rhs)
		if err != nil {
			return false, err
		}
		switch predicate {
		case llvm.IntUGT:
			return lhs > rhs, nil
		case llvm.IntUGE:
			return lhs >= rhs, nil
		case llvm.IntULT:
			return lhs < rhs, nil
		default:
			return lhs <= rhs, nil
		}
	case llvm.IntSGT, llvm.IntSGE, llvm.IntSLT, llvm.IntSLE:
		lhs, rhs, err := r.intOperands(lhs, rhs)
		if err != nil {
			return false, err
		}
		switch predicate {
		case llvm.IntSGT:
			return lhs > rhs, nil
		case llvm.IntSGE:
			return lhs >= rhs, nil
		case llvm.IntSLT:
			return lhs < rhs, nil
		default:
			return lhs <= rhs, nil
		}
	default:
		// _should_ be unreachable, until LLVM adds new icmp operands (unlikely)
		return false, errors.New("interp: unsupported icmp")
	}
}

// interpretAtomicRMW returns the value an atomicrmw stores. It returns false
// if the operation must be done at runtime.
func (r *runner) interpretAtomicRMW(op llvm.AtomicRMWBinOp, old, val value) (value, bool) {
	if op == llvm.AtomicRMWBinOpXchg {
		return val, true
	}
	oldUint, valUint, err := r.uintOperands(old, val)
	if err != nil {
		return nil, false
	}
	oldInt, valInt, _ := r.intOperands(old, val)
	var result uint64
	switch op {
	case llvm.AtomicRMWBinOpAdd:
		result = oldUint + valUint
	case llvm.AtomicRMWBinOpSub:
		result = oldUint - valUint
	case llvm.AtomicRMWBinOpAnd:
		result = oldUint & valUint
	case llvm.AtomicRMWBinOpNand:
		result = ^(oldUint & valUint)
	case llvm.AtomicRMWBinOpOr:
		result = oldUint | valUint
	case llvm.AtomicRMWBinOpXor:
		result = oldUint ^ valUint
	case llvm.AtomicRMWBinOpMax:
		result = uint64(max(oldInt, valInt))
	case llvm.AtomicRMWBinOpMin:
		result = uint64(min(oldInt, valInt))
	case llvm.AtomicRMWBinOpUMax:
		result = max(oldUint, valUint)
	case llvm.AtomicRMWBinOpUMin:
		result = min(oldUint, valUint)
	default:
		return nil, false
	}
	return makeLiteralInt(result, int(val.len(r)*8)), true
}

// isAliasObject reports whether ptr points to an alias that getValue did not
// replace with its aliasee.
func (r *runner) isAliasObject(ptr pointerValue) bool {
	index := int(ptr.index())
	return index < len(r.objects) && !r.objects[index].llvmGlobal.IsNil() && !r.objects[index].llvmGlobal.IsAGlobalAlias().IsNil()
}

// objectAlign returns the alignment of the object that ptr points into.
func (r *runner) objectAlign(mem *memoryView, ptr pointerValue) int {
	obj := mem.get(ptr.index())
	if !obj.llvmGlobal.IsNil() {
		if obj.llvmGlobal.IsAGlobalVariable().IsNil() {
			// An alias has no alignment. A function address can have low bits set,
			// such as the Thumb bit.
			return 1
		}
		if align := obj.llvmGlobal.Alignment(); align != 0 {
			return align
		}
		return r.targetData.ABITypeAlignment(obj.llvmGlobal.GlobalValueType())
	}
	if obj.align == 0 {
		// toLLVMValue creates the global with maxAlign.
		return r.maxAlign
	}
	return obj.align
}

func (r *runner) uintOperands(lhs, rhs value) (uint64, uint64, error) {
	if lhs.len(r) > 8 || rhs.len(r) > 8 {
		return 0, 0, errUnsupportedInst
	}
	lhsUint, err := lhs.Uint(r)
	if err != nil {
		return 0, 0, err
	}
	rhsUint, err := rhs.Uint(r)
	return lhsUint, rhsUint, err
}

func (r *runner) intOperands(lhs, rhs value) (int64, int64, error) {
	if lhs.len(r) > 8 || rhs.len(r) > 8 {
		return 0, 0, errUnsupportedInst
	}
	lhsInt, err := lhs.Int(r)
	if err != nil {
		return 0, 0, err
	}
	rhsInt, err := rhs.Int(r)
	return lhsInt, rhsInt, err
}

func (r *runner) evaluateBitCast(fn *function, inst instruction, operands []value, locals []value, mem *memoryView) *Error {
	// Various bitcast-like instructions that all keep the same bits
	// while changing the LLVM type.
	// Because interp doesn't preserve the type, these operations are
	// identity operations.
	var bits int
	switch inst.opcode {
	case llvm.BitCast:
		bits = int(operands[0].len(r) * 8)
	case llvm.IntToPtr:
		bits = int(r.pointerSize * 8)
	case llvm.PtrToInt, llvmutil.PtrToAddr:
		bits = inst.llvmInst.Type().IntTypeWidth()
	}
	if int(operands[0].len(r)*8) != bits {
		// ptrtoint and inttoptr truncate or zero-extend when sizes differ.
		// https://llvm.org/docs/LangRef.html#ptrtoint-to-instruction
		_, isPtr := operands[0].(pointerValue)
		if raw, ok := operands[0].(rawValue); ok && raw.hasPointer() {
			isPtr = true
		}
		if isPtr || (bits != 8 && bits != 16 && bits != 32 && bits != 64) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		value, err := operands[0].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		locals[inst.localIndex] = makeLiteralInt(value, bits)
		return nil
	}
	if r.debug {
		r.debugf("%s: %v", instructionNameMap[inst.opcode], operands[0])
	}
	locals[inst.localIndex] = operands[0]
	return nil
}

func (r *runner) evaluateIntResize(inst instruction, operands []value, locals []value) *Error {
	// Change the size of an integer to a larger or smaller bit width.
	// We make use of the fact that the Uint() function already
	// zero-extends the value and that Int() already sign-extends the
	// value, so we only need to truncate it to the appropriate bit
	// width. This means we can implement sext, zext and trunc in the
	// same way, by first {zero,sign}extending all the way up to uint64
	// and then truncating it as necessary.
	var value uint64
	if inst.opcode == llvm.SExt {
		n, err := operands[0].Int(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		value = uint64(n)
	} else {
		n, err := operands[0].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		value = n
	}
	bitwidth := operands[1].(literalValue).value.(uint64)
	if r.debug {
		r.debugf("%s: %v %v", instructionNameMap[inst.opcode], value, bitwidth)
	}
	if inst.opcode == llvm.SExt && bitwidth == 128 {
		locals[inst.localIndex] = literalValue{uint128{value, uint64(int64(value) >> 63)}}
		return nil
	}
	locals[inst.localIndex] = makeLiteralInt(value, int(bitwidth))
	return nil
}

func (r *runner) evaluateIntToFloat(inst instruction, operands []value, locals []value) *Error {
	var value float64
	switch inst.opcode {
	case llvm.SIToFP:
		n, err := operands[0].Int(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		value = float64(n)
	case llvm.UIToFP:
		n, err := operands[0].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		value = float64(n)
	}
	bitwidth := operands[1].(literalValue).value.(uint64)
	if r.debug {
		r.debugf("%s: %v %v", instructionNameMap[inst.opcode], value, bitwidth)
	}
	switch bitwidth {
	case 64:
		locals[inst.localIndex] = literalValue{math.Float64bits(value)}
	case 32:
		locals[inst.localIndex] = literalValue{math.Float32bits(float32(value))}
	default:
		return r.errorAt(inst, errors.New("interp: unknown integer size in sitofp/uitofp"))
	}
	return nil
}

func (r *runner) evaluateICmp(inst instruction, operands []value, locals []value) *Error {
	predicate := llvm.IntPredicate(operands[2].(literalValue).value.(uint8))
	lhs := operands[0]
	rhs := operands[1]
	result, err := r.interpretICmp(lhs, rhs, predicate)
	if err != nil {
		return r.errorAt(inst, err)
	}
	if result {
		locals[inst.localIndex] = literalValue{uint8(1)}
	} else {
		locals[inst.localIndex] = literalValue{uint8(0)}
	}
	if r.debug {
		r.debugf("icmp: %v %v %v -> %v", operands[0], intPredicateString(predicate), operands[1], result)
	}
	return nil
}

func (r *runner) evaluateFCmp(inst instruction, operands []value, locals []value) *Error {
	predicate := llvm.FloatPredicate(operands[2].(literalValue).value.(uint8))
	var result bool
	lhsBits, rhsBits, err := r.uintOperands(operands[0], operands[1])
	if err != nil {
		return r.errorAt(inst, err)
	}
	var lhs, rhs float64
	switch operands[0].len(r) {
	case 8:
		lhs = math.Float64frombits(lhsBits)
		rhs = math.Float64frombits(rhsBits)
	case 4:
		lhs = float64(math.Float32frombits(uint32(lhsBits)))
		rhs = float64(math.Float32frombits(uint32(rhsBits)))
	default:
		return r.errorAt(inst, errors.New("interp: unknown float type"))
	}
	// Ordered predicates are false and unordered predicates are true if
	// either operand is NaN. See https://llvm.org/docs/LangRef.html#fcmp-instruction
	unordered := math.IsNaN(lhs) || math.IsNaN(rhs)
	switch predicate {
	case llvm.FloatPredicateFalse:
		result = false
	case llvm.FloatOEQ:
		result = lhs == rhs
	case llvm.FloatOGT:
		result = lhs > rhs
	case llvm.FloatOGE:
		result = lhs >= rhs
	case llvm.FloatOLT:
		result = lhs < rhs
	case llvm.FloatOLE:
		result = lhs <= rhs
	case llvm.FloatONE:
		result = !unordered && lhs != rhs
	case llvm.FloatORD:
		result = !unordered
	case llvm.FloatUEQ:
		result = unordered || lhs == rhs
	case llvm.FloatUGT:
		result = unordered || lhs > rhs
	case llvm.FloatUGE:
		result = unordered || lhs >= rhs
	case llvm.FloatULT:
		result = unordered || lhs < rhs
	case llvm.FloatULE:
		result = unordered || lhs <= rhs
	case llvm.FloatUNE:
		result = lhs != rhs
	case llvm.FloatUNO:
		result = unordered
	case llvm.FloatPredicateTrue:
		result = true
	default:
		return r.rollbackAt(inst, "unsupported fcmp")
	}
	if result {
		locals[inst.localIndex] = literalValue{uint8(1)}
	} else {
		locals[inst.localIndex] = literalValue{uint8(0)}
	}
	if r.debug {
		r.debugf("fcmp: %v %v %v -> %v", operands[0], predicate, operands[1], result)
	}
	return nil
}

func (r *runner) evaluateAlloca(inst instruction, operands []value, locals []value) {
	// Alloca normally allocates some stack memory. In the interpreter,
	// it allocates a global instead.
	// This can likely be optimized, as all it really needs is an alloca
	// in the initAll function and creating a global is wasteful for
	// this purpose.

	// Create the new object.
	size := operands[0].(literalValue).value.(uint64)
	alloca := object{
		llvmType:   inst.llvmInst.AllocatedType(),
		globalName: r.pkgName + "$alloca",
		buffer:     newRawValue(uint32(size)),
		size:       uint32(size),
		align:      inst.llvmInst.Alignment(),
	}
	index := len(r.objects)
	r.objects = append(r.objects, alloca)

	// Create a pointer to this object (an alloca produces a pointer).
	ptr := newPointerValue(r, index, 0)
	if r.debug {
		r.debugf("alloca: %v -> %v", operands, ptr)
	}
	locals[inst.localIndex] = ptr
}

func (r *runner) evaluateGEP(inst instruction, operands []value, locals []value) *Error {
	// GetElementPtr does pointer arithmetic, changing the offset of the
	// pointer into the underlying object.
	var offset int64
	for i := 1; i < len(operands); i += 2 {
		index, err := operands[i].Int(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		elementSize := int64(operands[i+1].(literalValue).value.(uint64))
		if elementSize < 0 {
			// This is a struct field.
			offset += index
		} else {
			// This is a normal GEP, probably an array index.
			offset += elementSize * index
		}
	}
	ptr, err := operands[0].asPointer(r)
	if err != nil {
		if err != errIntegerAsPointer {
			return r.errorAt(inst, err)
		}
		// GEP on fixed pointer value (for example, memory-mapped I/O).
		ptrValue, err := operands[0].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		locals[inst.localIndex] = makeLiteralInt(ptrValue+uint64(offset), int(operands[0].len(r)*8))
		return nil
	}
	ptr, err = ptr.addOffset(offset)
	if err != nil {
		return r.errorAt(inst, err)
	}
	locals[inst.localIndex] = ptr
	if r.debug {
		r.debugf("gep: %v -> %v", operands, ptr)
	}
	return nil
}

func (r *runner) evaluateSelect(inst instruction, operands []value, locals []value) *Error {
	// Select is much like a ternary operator: it picks a result from
	// the second and third operand based on the boolean first operand.
	cond, err := operands[0].Uint(r)
	if err != nil {
		return r.errorAt(inst, err)
	}
	var result value
	switch cond {
	case 1:
		result = operands[1]
	case 0:
		result = operands[2]
	default:
		return r.errorAt(inst, errors.New("interp: select condition must be 0 or 1"))
	}
	locals[inst.localIndex] = result
	if r.debug {
		r.debugf("select %v -> %v", operands, result)
	}
	return nil
}

func (r *runner) evaluateExtractValue(fn *function, inst instruction, operands []value, locals []value, mem *memoryView) *Error {
	agg := operands[0].asRawValue(r)
	offset := operands[1].(literalValue).value.(uint64)
	size := operands[2].(literalValue).value.(uint64)
	elt, ok := agg.slice(r, uint32(offset), uint32(offset+size))
	if !ok {
		return r.runAtRuntime(fn, inst, locals, mem)
	}
	if r.debug {
		r.debugf("extractvalue: %v -> %v", operands, elt)
	}
	locals[inst.localIndex] = elt
	return nil
}

func (r *runner) evaluateInsertValue(fn *function, inst instruction, operands []value, locals []value, mem *memoryView) *Error {
	agg := operands[0].asRawValue(r)
	elt := operands[1].asRawValue(r)
	offset := uint32(operands[2].(literalValue).value.(uint64))
	newagg := agg.clone().(rawValue)
	if !newagg.write(r, offset, elt) {
		return r.runAtRuntime(fn, inst, locals, mem)
	}
	if r.debug {
		r.debugf("insertvalue: %v -> %v", operands, newagg)
	}
	locals[inst.localIndex] = newagg
	return nil
}

func (r *runner) evaluateCall(fn *function, inst instruction, operands []value, locals []value, mem *memoryView, frames []value) *Error {
	fnPtr, err := operands[0].asPointer(r)
	if err != nil {
		return r.errorAt(inst, err)
	}
	callFn := r.getFunction(fnPtr.llvmValue(mem))
	switch {
	case callFn.name == "runtime.trackPointer":
		// Allocas and such are created as globals, so don't need a
		// runtime.trackPointer.
		// Unless the object is allocated at runtime for example, in
		// which case this call won't even get to this point but will
		// already be emitted in initAll.
		return nil
	case callFn.name == "runtime._recover":
		// Panicking calls stay at runtime, so recover returns nil here.
		// https://go.dev/ref/spec#Handling_panics
		locals[inst.localIndex] = r.getValue(llvm.ConstNull(inst.llvmInst.Type()))
	case strings.HasPrefix(callFn.name, "runtime.print") || callFn.name == "runtime._panic" ||
		callFn.name == "os.runtime_args" || callFn.name == "internal/task.start" || callFn.name == "internal/task.Current" ||
		callFn.name == "time.startTimer" || callFn.name == "time.stopTimer" || callFn.name == "time.resetTimer":
		// These functions should be run at runtime. Specifically:
		//   * Print and panic functions are best emitted directly without
		//     interpreting them, otherwise we get a ton of putchar (etc.)
		//     calls.
		//   * os.runtime_args reads globals that are initialized outside
		//     the view of the interp package so it always needs to be run
		//     at runtime.
		//   * internal/task.start, internal/task.Current: start and read scheduler state,
		//     which is modified elsewhere.
		//   * Timer functions access runtime internal state which may
		//     not be initialized.
		return r.runAtRuntime(fn, inst, locals, mem)
	case callFn.name == "internal/task.Pause" || callFn.name == "internal/task.PauseLocked":
		// Task scheduling isn't possible at compile time.
		return r.rollbackAt(inst, "goroutine would block")
	case callFn.name == "runtime.fastrand" || callFn.name == "runtime.fastrand64":
		// Use a local sequence instead of the global RNG state. The
		// state is replaced by initRand before initAll runs anyway.
		width := inst.llvmInst.Type().IntTypeWidth()
		var result uint64
		if width == 64 {
			r.xorshift64State = xorshiftMult64(r.xorshift64State)
			result = r.xorshift64State
		} else {
			r.xorshift32State = xorshift32(r.xorshift32State)
			result = uint64(r.xorshift32State)
		}
		locals[inst.localIndex] = makeLiteralInt(result, width)
		if r.debug {
			r.debugf("%s -> %v", callFn.name, result)
		}
	case callFn.name == "runtime.nanotime" && r.pkgName == "time":
		// The time package contains a call to runtime.nanotime.
		// This appears to be to work around a limitation in Windows
		// Server 2008:
		//   > Monotonic times are reported as offsets from startNano.
		//   > We initialize startNano to runtimeNano() - 1 so that on systems where
		//   > monotonic time resolution is fairly low (e.g. Windows 2008
		//   > which appears to have a default resolution of 15ms),
		//   > we avoid ever reporting a monotonic time of 0.
		//   > (Callers may want to use 0 as "time not set".)
		// Simply let runtime.nanotime return 0 in this case, which
		// should be fine and avoids a call to runtime.nanotime. It
		// means that monotonic time in the time package is counted from
		// time.Time{}.Sub(1), which should be fine.
		locals[inst.localIndex] = literalValue{uint64(0)}
	case callFn.name == "runtime.alloc" || callFn.name == "runtime.alloc_noheap" || callFn.name == "runtime.alloc_zero":
		// Allocate heap memory. At compile time, this is instead done
		// by creating a global variable.

		// Get the requested memory size to be allocated.
		size, err := operands[1].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}

		// Get the object layout, if it is available.
		llvmLayoutType := r.getLLVMTypeFromLayout(operands[2])

		// Get the alignment of the memory to be allocated.
		alignment := 0 // use default alignment if unset
		alignAttr := inst.llvmInst.GetCallSiteEnumAttribute(0, llvm.AttributeKindID("align"))
		if !alignAttr.IsNil() {
			alignment = int(alignAttr.GetEnumValue())
		}

		// Create the object.
		alloc := object{
			globalName:     r.pkgName + "$alloc",
			align:          alignment,
			llvmLayoutType: llvmLayoutType,
			buffer:         newRawValue(uint32(size)),
			size:           uint32(size),
		}
		index := len(r.objects)
		r.objects = append(r.objects, alloc)

		// And create a pointer to this object, for working with it (so
		// that stores to it copy it, etc).
		ptr := newPointerValue(r, index, 0)
		if r.debug {
			r.debugf("runtime.alloc: %v -> %v", size, ptr)
		}
		locals[inst.localIndex] = ptr
	case strings.HasPrefix(callFn.name, "llvm.uadd.with.overflow.i"), strings.HasPrefix(callFn.name, "llvm.usub.with.overflow.i"):
		result, ok, err := interpretOverflow(r, inst.llvmInst.Type(), strings.HasPrefix(callFn.name, "llvm.usub."), operands[1], operands[2])
		if err != nil || !ok {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		locals[inst.localIndex] = result
		if r.debug {
			r.debugf("%s: %v %v -> %v", callFn.name, operands[1], operands[2], result)
		}
	case strings.HasPrefix(callFn.name, "llvm.fshl.i"), strings.HasPrefix(callFn.name, "llvm.fshr.i"):
		width := inst.llvmInst.Type().IntTypeWidth()
		if width != 8 && width != 16 && width != 32 && width != 64 {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		a, b, err := r.uintOperands(operands[1], operands[2])
		if err != nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		c, err := operands[3].Uint(r)
		if err != nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		mask := ^uint64(0) >> (64 - width)
		a &= mask
		b &= mask
		shift := c % uint64(width)
		var result uint64
		if strings.HasPrefix(callFn.name, "llvm.fshl.i") {
			if shift == 0 {
				result = a
			} else {
				result = (a << shift) | (b >> (uint64(width) - shift))
			}
		} else {
			if shift == 0 {
				result = b
			} else {
				result = (a << (uint64(width) - shift)) | (b >> shift)
			}
		}
		locals[inst.localIndex] = makeLiteralInt(result, width)
	case strings.HasPrefix(callFn.name, "llvm.ctlz.i"):
		width := inst.llvmInst.Type().IntTypeWidth()
		x, isZeroPoison, err := r.uintOperands(operands[1], operands[2])
		if err != nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		// A zero input is poison when the flag is set.
		// https://llvm.org/docs/LangRef.html#llvm-ctlz-intrinsic
		if (width != 8 && width != 16 && width != 32 && width != 64) || (x == 0 && isZeroPoison != 0) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		count := width - bits.Len64(x)
		locals[inst.localIndex] = makeLiteralInt(uint64(count), width)
	case strings.HasPrefix(callFn.name, "llvm.umin."), strings.HasPrefix(callFn.name, "llvm.umax."):
		lhs, rhs, err := r.uintOperands(operands[1], operands[2])
		if err != nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		result := min(lhs, rhs)
		if strings.HasPrefix(callFn.name, "llvm.umax.") {
			result = max(lhs, rhs)
		}
		locals[inst.localIndex] = makeLiteralInt(result, inst.llvmInst.Type().IntTypeWidth())
	case strings.HasPrefix(callFn.name, "llvm.smin."), strings.HasPrefix(callFn.name, "llvm.smax."):
		lhs, rhs, err := r.intOperands(operands[1], operands[2])
		if err != nil {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		result := min(lhs, rhs)
		if strings.HasPrefix(callFn.name, "llvm.smax.") {
			result = max(lhs, rhs)
		}
		locals[inst.localIndex] = makeLiteralInt(uint64(result), inst.llvmInst.Type().IntTypeWidth())
	case strings.HasPrefix(callFn.name, "llvm.memset.p0"):
		nBytes, err := operands[3].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		volatile, err := operands[4].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if volatile != 0 {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		if nBytes == 0 {
			return nil
		}
		dst, err := operands[1].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		obj := mem.get(dst.index())
		if mem.noStoreAllowed(dst) || obj.buffer == nil || uint64(dst.offset())+nBytes > uint64(obj.size) {
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		fill, err := operands[2].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		buf := newRawValue(uint32(nBytes))
		for i := range buf.buf {
			buf.buf[i] = byte(fill)
		}
		if !mem.store(buf, dst) {
			// The memset writes some but not all bytes of a pointer.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
	case strings.HasPrefix(callFn.name, "llvm.memcpy.p0") || strings.HasPrefix(callFn.name, "llvm.memmove.p0"):
		// Copy a block of memory from one pointer to another.
		volatile, err := operands[4].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if volatile != 0 {
			// This is a volatile copy/move.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		nBytes, err := operands[3].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if nBytes != 0 {
			// Only try to copy bytes when there are any bytes to copy.
			// This is not just an optimization. If one of the pointers
			// (or both) are nil, the asPointer method call will fail
			// even though copying a nil slice is allowed.
			dst, err := operands[1].asPointer(r)
			if err != nil {
				return r.errorAt(inst, err)
			}
			src, err := operands[2].asPointer(r)
			if err != nil {
				return r.errorAt(inst, err)
			}
			if mem.hasExternalStore(src) || mem.noStoreAllowed(dst) {
				// These are the same checks as there are on llvm.Load
				// and llvm.Store in the interpreter. Copying is
				// essentially loading from the source array and storing
				// to the destination array, hence why we need to do the
				// same checks here.
				// This fixes the following bug:
				// https://github.com/tinygo-org/tinygo/issues/3890
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			srcObj := mem.get(src.index())
			dstObj := mem.get(dst.index())
			if srcObj.buffer == nil || dstObj.buffer == nil {
				// If the buffer is nil, it means the memory is external.
				// This can happen for example when copying data out of
				// a //go:embed slice, which is not available at interp
				// time.
				// See: https://github.com/tinygo-org/tinygo/issues/4895
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			if uint64(dst.offset())+nBytes > uint64(dstObj.size) || uint64(src.offset())+nBytes > uint64(srcObj.size) {
				// The copy goes past the end of one of the objects, for
				// example in a branch that interp can't prove is dead.
				// Leave it for runtime, as memset does, instead of
				// panicking here.
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			srcBytes, ok := srcObj.buffer.asRawValue(r).slice(r, src.offset(), src.offset()+uint32(nBytes))
			if !ok || !r.pointersFit(dstObj, dst.offset(), srcBytes) || !mem.writeRaw(dst.index(), dst.offset(), srcBytes) {
				// The copy reads or writes some but not all bytes of a
				// pointer, or the write-back type of the destination cannot
				// hold a pointer in the copied bytes.
				return r.runAtRuntime(fn, inst, locals, mem)
			}
		}
	case callFn.name == "memcmp":
		// Compare two byte strings.
		nBytes, err := operands[3].Uint(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		var cmp uint64
		if nBytes != 0 {
			lhs, err := operands[1].asPointer(r)
			if err != nil {
				return r.errorAt(inst, err)
			}
			rhs, err := operands[2].asPointer(r)
			if err != nil {
				return r.errorAt(inst, err)
			}
			if mem.hasExternalStore(lhs) || mem.hasExternalStore(rhs) {
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			lhsObj := mem.get(lhs.index())
			rhsObj := mem.get(rhs.index())
			if lhsObj.buffer == nil || rhsObj.buffer == nil {
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			if uint64(lhs.offset())+nBytes > uint64(lhsObj.size) || uint64(rhs.offset())+nBytes > uint64(rhsObj.size) {
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			lhsData, ok := lhsObj.buffer.asRawValue(r).slice(r, lhs.offset(), lhs.offset()+uint32(nBytes))
			if !ok {
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			rhsData, ok := rhsObj.buffer.asRawValue(r).slice(r, rhs.offset(), rhs.offset()+uint32(nBytes))
			if !ok {
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			if !slices.Equal(lhsData.pointers, rhsData.pointers) {
				// We could try to handle this case, but it would be extremely difficult.
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			for i, l := range lhsData.buf {
				r := rhsData.buf[i]
				if l != r {
					cmp = uint64(int64(l) - int64(r))
					break
				}
			}
		}
		locals[inst.localIndex] = makeLiteralInt(cmp, inst.llvmInst.Type().IntTypeWidth())
	case callFn.name == "runtime.typeAssert":
		// This function must be implemented manually as it is normally
		// implemented by the interface lowering pass.
		if r.debug {
			r.debugf("typeassert: %v", operands[1:])
		}
		assertedType, err := operands[2].toLLVMValue(inst.llvmInst.Operand(1).Type(), mem)
		if err != nil {
			return r.errorAt(inst, err)
		}
		actualType, err := operands[1].toLLVMValue(inst.llvmInst.Operand(0).Type(), mem)
		if err != nil {
			return r.errorAt(inst, err)
		}
		if !actualType.IsAConstantInt().IsNil() && actualType.ZExtValue() == 0 {
			locals[inst.localIndex] = literalValue{uint8(0)}
			return nil
		}
		// Strip pointer casts (bitcast, getelementptr).
		for !actualType.IsAConstantExpr().IsNil() {
			opcode := actualType.Opcode()
			if opcode != llvm.GetElementPtr && opcode != llvm.BitCast {
				break
			}
			actualType = actualType.Operand(0)
		}
		if strings.TrimPrefix(actualType.Name(), "reflect/types.type:") == strings.TrimPrefix(assertedType.Name(), "reflect/types.typeid:") {
			locals[inst.localIndex] = literalValue{uint8(1)}
		} else {
			locals[inst.localIndex] = literalValue{uint8(0)}
		}
	case callFn.name == "__tinygo_interp_raise_test_error":
		// Special function that will trigger an error.
		// This is used to test error reporting.
		return r.errorAt(inst, errors.New("interp: test error"))
	case strings.HasSuffix(callFn.name, "$invoke"):
		// This thunk is the interface method dispatcher: it is called
		// with all regular parameters and a type code. It will then
		// call the concrete method for it.
		if r.debug {
			r.debugf("invoke method: %v", operands[1:])
		}

		// Load the type code and method set of the interface value.
		typecodePtr, err := operands[len(operands)-2].asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		typecodePtrOffset, err := typecodePtr.addOffset(-int64(r.pointerSize))
		if err != nil {
			return r.errorAt(inst, err)
		}
		methodSetPtr, err := mem.load(typecodePtrOffset, r.pointerSize).asPointer(r)
		if err != nil {
			return r.errorAt(inst, err)
		}
		methodSet := mem.get(methodSetPtr.index()).llvmGlobal.Initializer()

		// We don't need to load the interface method set.

		// Load the signature of the to-be-called function.
		llvmFn := inst.llvmInst.CalledValue()
		invokeName := llvmutil.ReadInterfaceStub(llvmFn).Invoke
		signature := r.mod.NamedGlobal(invokeName)

		// Iterate through all methods, looking for the one method that
		// should be returned.
		var method llvm.Value
		signatures := methodSet.AggregateElement(1)
		methods := methodSet.AggregateElement(2)
		for i := range int(methodSet.AggregateElement(0).ZExtValue()) {
			if signatures.AggregateElement(i) == signature {
				method = methods.AggregateElement(i)
				break
			}
		}
		if method.IsNil() {
			return r.errorAt(inst, errors.New("interp: could not find method: "+invokeName))
		}

		// Change the to-be-called function to the underlying method to
		// be called and fall through to the default case.
		callFn = r.getFunction(method)
		fallthrough
	default:
		if len(callFn.blocks) == 0 {
			// Call to a function declaration without a definition
			// available.
			return r.runAtRuntime(fn, inst, locals, mem)
		}
		// Call a function with a definition available. Run it as usual,
		// possibly trying to recover from it if it failed to execute.
		if r.debug {
			argStrings := make([]string, len(operands)-1)
			for i, v := range operands[1:] {
				argStrings[i] = v.String()
			}
			r.debugf("call: %s(%s)", callFn.name, strings.Join(argStrings, ", "))
		}
		retval, callMem, callErr := r.run(callFn, operands[1:], mem, frames)
		if callErr != nil {
			if isRecoverableError(callErr.Err) {
				// This error can be recovered by doing the call at
				// runtime instead of at compile time. But we need to
				// revert any changes made by the call first.
				if r.debug {
					r.debugf("!! revert because of error: %s", callErr.Error())
				}
				callMem.revert()
				return r.runAtRuntime(fn, inst, locals, mem)
			}
			// Add to the traceback, so that error handling code can see
			// how this function got called.
			callErr.Traceback = append(callErr.Traceback, ErrorLine{
				Pos:  getPosition(inst.llvmInst),
				inst: inst.llvmInst,
			})
			return callErr
		}
		locals[inst.localIndex] = retval
		mem.extend(callMem)
	}
	return nil
}

func (r *runner) runAtRuntime(fn *function, inst instruction, locals []value, mem *memoryView) *Error {
	if !fn.deferFrame.IsNil() {
		return r.rollbackAt(inst, "cannot partially evaluate a function with defer: "+opcodeName(inst.llvmInst))
	}
	if fn.noruntime {
		return r.rollbackAt(inst, "cannot partially evaluate a //go:noruntime function: "+opcodeName(inst.llvmInst))
	}
	numOperands := inst.llvmInst.OperandsCount()
	operands := make([]llvm.Value, numOperands)
	for i := range numOperands {
		operand := inst.llvmInst.Operand(i)
		if !operand.IsAInstruction().IsNil() || !operand.IsAArgument().IsNil() {
			var err error
			operand, err = locals[fn.locals[operand]].toLLVMValue(operand.Type(), mem)
			if err != nil {
				return r.errorAt(inst, err)
			}
		}
		operands[i] = operand
	}
	if r.debug {
		r.debugf("%s", inst.String())
	}
	var result llvm.Value
	switch inst.opcode {
	case llvm.Call:
		llvmFn := operands[len(operands)-1]
		args := operands[:len(operands)-1]
		for _, op := range operands {
			err := mem.markExternalStore(op)
			if err != nil {
				return r.errorAt(inst, err)
			}
		}
		result = r.builder.CreateCall(inst.llvmInst.CalledFunctionType(), llvmFn, args, inst.name)
		for i := 0; i <= len(args); i++ {
			for _, name := range []string{"signext", "zeroext"} {
				if attr := inst.llvmInst.GetCallSiteEnumAttribute(i, llvm.AttributeKindID(name)); !attr.IsNil() {
					result.AddCallSiteAttribute(i, attr)
				}
			}
		}
	case llvm.Load:
		err := mem.markExternalLoad(operands[0])
		if err != nil {
			return r.errorAt(inst, err)
		}
		result = r.builder.CreateLoad(inst.llvmInst.Type(), operands[0], inst.name)
		copyMemoryAccess(result, inst.llvmInst)
	case llvm.Store:
		// Runtime code can read objects through the stored value.
		for _, op := range operands {
			err := mem.markExternalStore(op)
			if err != nil {
				return r.errorAt(inst, err)
			}
		}
		result = r.builder.CreateStore(operands[0], operands[1])
		copyMemoryAccess(result, inst.llvmInst)
	case llvm.AtomicRMW, llvm.AtomicCmpXchg:
		for _, op := range operands {
			err := mem.markExternalStore(op)
			if err != nil {
				return r.errorAt(inst, err)
			}
		}
		if inst.opcode == llvm.AtomicRMW {
			op := llvm.AtomicRMWBinOp(inst.operands[2].(literalValue).value.(uint8))
			result = r.builder.CreateAtomicRMW(op, operands[0], operands[1], inst.llvmInst.Ordering(), inst.llvmInst.IsAtomicSingleThread())
		} else {
			result = r.builder.CreateAtomicCmpXchg(operands[0], operands[1], operands[2], inst.llvmInst.CmpXchgSuccessOrdering(), inst.llvmInst.CmpXchgFailureOrdering(), inst.llvmInst.IsAtomicSingleThread())
		}
		result.SetName(inst.name)
		result.SetVolatile(inst.llvmInst.IsVolatile())
		result.SetAlignment(inst.llvmInst.Alignment())
	case llvm.BitCast:
		result = r.builder.CreateBitCast(operands[0], inst.llvmInst.Type(), inst.name)
	case llvm.PtrToInt:
		result = r.builder.CreatePtrToInt(operands[0], inst.llvmInst.Type(), inst.name)
	case llvmutil.PtrToAddr:
		result = r.builder.CreateCast(operands[0], llvmutil.PtrToAddr, inst.llvmInst.Type(), inst.name)
	case llvm.IntToPtr:
		result = r.builder.CreateIntToPtr(operands[0], inst.llvmInst.Type(), inst.name)
	case llvm.ExtractValue:
		indices := inst.llvmInst.Indices()
		// Note: the Go LLVM API doesn't support multiple indices, so simulate
		// this operation with some extra extractvalue instructions. Hopefully
		// this is optimized to a single instruction.
		agg := operands[0]
		for i := 0; i < len(indices)-1; i++ {
			agg = r.builder.CreateExtractValue(agg, int(indices[i]), inst.name+".agg")
			mem.instructions = append(mem.instructions, agg)
		}
		result = r.builder.CreateExtractValue(agg, int(indices[len(indices)-1]), inst.name)
	case llvm.InsertValue:
		indices := inst.llvmInst.Indices()
		// Similar to extractvalue, we're working around a limitation in the Go
		// LLVM API here by splitting the insertvalue into multiple instructions
		// if there is more than one operand.
		agg := operands[0]
		aggregates := []llvm.Value{agg}
		for i := 0; i < len(indices)-1; i++ {
			agg = r.builder.CreateExtractValue(agg, int(indices[i]), inst.name+".agg"+strconv.Itoa(i))
			aggregates = append(aggregates, agg)
			mem.instructions = append(mem.instructions, agg)
		}
		result = operands[1]
		for i, indice := range slices.Backward(indices) {
			agg := aggregates[i]
			result = r.builder.CreateInsertValue(agg, result, int(indice), inst.name+".insertvalue"+strconv.Itoa(i))
			if i != 0 { // don't add last result to mem.instructions as it will be done at the end already
				mem.instructions = append(mem.instructions, result)
			}
		}

	case llvm.Add:
		result = r.builder.CreateAdd(operands[0], operands[1], inst.name)
	case llvm.Sub:
		result = r.builder.CreateSub(operands[0], operands[1], inst.name)
	case llvm.Mul:
		result = r.builder.CreateMul(operands[0], operands[1], inst.name)
	case llvm.UDiv:
		result = r.builder.CreateUDiv(operands[0], operands[1], inst.name)
	case llvm.SDiv:
		result = r.builder.CreateSDiv(operands[0], operands[1], inst.name)
	case llvm.URem:
		result = r.builder.CreateURem(operands[0], operands[1], inst.name)
	case llvm.SRem:
		result = r.builder.CreateSRem(operands[0], operands[1], inst.name)
	case llvm.ZExt:
		result = r.builder.CreateZExt(operands[0], inst.llvmInst.Type(), inst.name)
	default:
		if inst.branch || inst.opcode == llvm.Switch || inst.opcode == llvm.IndirectBr {
			return r.rollbackAt(inst, "branch on a value not known at compile time")
		}
		return r.rollbackAt(inst, "cannot emit instruction at runtime: "+opcodeName(inst.llvmInst))
	}
	locals[inst.localIndex] = localValue{result}
	mem.instructions = append(mem.instructions, result)
	return nil
}

func intPredicateString(predicate llvm.IntPredicate) string {
	switch predicate {
	case llvm.IntEQ:
		return "eq"
	case llvm.IntNE:
		return "ne"
	case llvm.IntUGT:
		return "ugt"
	case llvm.IntUGE:
		return "uge"
	case llvm.IntULT:
		return "ult"
	case llvm.IntULE:
		return "ule"
	case llvm.IntSGT:
		return "sgt"
	case llvm.IntSGE:
		return "sge"
	case llvm.IntSLT:
		return "slt"
	case llvm.IntSLE:
		return "sle"
	default:
		return "cmp?"
	}
}

// debugf prints a debug line indented by the call depth.
func (r *runner) debugf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, strings.Repeat("    ", r.depth)+format+"\n", args...)
}

// copyMemoryAccess copies the alignment, volatile flag and atomic ordering of
// the load or store src to dst.
func copyMemoryAccess(dst, src llvm.Value) {
	dst.SetAlignment(src.Alignment())
	dst.SetVolatile(src.IsVolatile())
	dst.SetOrdering(src.Ordering())
}
