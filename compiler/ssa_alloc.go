package compiler

import (
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ssa"
)

// canStackAllocLocalScalarArray checks whether an array marked as escaping
// by the SSA builder can be allocated on the stack.
// Only explicitly supported uses are accepted.
func canStackAllocLocalScalarArray(a *ssa.Alloc) bool {
	arr, ok := a.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Array)
	if !ok || !isScalarElement(arr.Elem()) {
		return false
	}

	if isBlockInCycle(a.Block()) {
		return false
	}

	if a.Referrers() == nil {
		return false
	}

	for _, ref := range *a.Referrers() {
		switch r := ref.(type) {
		case *ssa.DebugRef:
		case *ssa.UnOp:
			if r.Op != token.MUL {
				return false
			}
		case *ssa.Store:
			if r.Addr != a {
				return false
			}
		case *ssa.Slice:
			if !isLocalSlice(r, true) {
				return false
			}
		case *ssa.IndexAddr:
			if !isLocalScalarAddress(r) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// isBlockInCycle reports whether a basic block can reach itself.
// Allocations in such blocks are excluded to avoid reusing storage
// across multiple executions of the allocation.
func isBlockInCycle(block *ssa.BasicBlock) bool {
	visited := make(map[*ssa.BasicBlock]bool)
	pending := append([]*ssa.BasicBlock(nil), block.Succs...)

	for len(pending) != 0 {
		n := len(pending) - 1
		current := pending[n]
		pending = pending[:n]

		if current == block {
			return true
		}

		if visited[current] {
			continue
		}

		visited[current] = true
		pending = append(pending, current.Succs...)
	}

	return false
}

// isLocalScalarAddress checks whether an element address is used only
// for direct loads and stores.
func isLocalScalarAddress(addr *ssa.IndexAddr) bool {
	if addr.Referrers() == nil {
		return false
	}

	for _, ref := range *addr.Referrers() {
		switch r := ref.(type) {
		case *ssa.DebugRef:
		case *ssa.UnOp:
			if r.Op != token.MUL {
				return false
			}
		case *ssa.Store:
			if r.Addr != addr {
				return false
			}
		default:
			return false
		}
	}

	return true
}

// isLocalSlice checks whether a slice is used without escaping.
// When allowCalls is true, one level of static function calls
// can also be analyzed.
func isLocalSlice(s ssa.Value, allowCalls bool) bool {
	if s.Referrers() == nil {
		return false
	}

	for _, ref := range *s.Referrers() {
		switch r := ref.(type) {
		case *ssa.DebugRef:
		case *ssa.Call:
			if builtin, ok := r.Call.Value.(*ssa.Builtin); ok {
				switch builtin.Name() {
				case "copy", "len", "cap":
				default:
					return false
				}
			} else if !allowCalls || !isLocalSliceCall(r, s) {
				return false
			}
		case *ssa.IndexAddr:
			if !isLocalScalarAddress(r) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// isLocalSliceCall checks whether the corresponding parameters of a
// statically known callee are used without escaping.
// Further non-builtin function calls are conservatively rejected.
func isLocalSliceCall(call *ssa.Call, s ssa.Value) bool {
	callee := call.Call.StaticCallee()
	if callee == nil || len(callee.Blocks) == 0 {
		return false
	}

	if len(call.Call.Args) != len(callee.Params) {
		return false
	}

	found := false
	for i, arg := range call.Call.Args {
		if arg == s {
			found = true
			if !isLocalSlice(callee.Params[i], false) {
				return false
			}
		}
	}
	return found
}

// maxSSAPromotedStackBytes limits the total size of additional stack
// allocations introduced by this analysis in each function.
// This experimental limit does not bound the entire stack frame
// or the stack usage of the call chain.
const maxSSAPromotedStackBytes uint64 = 128

// canPromoteLocalScalarArray checks whether an allocation can be promoted
// within the remaining per-function stack budget.
func (b *builder) canPromoteLocalScalarArray(a *ssa.Alloc, size uint64) bool {
	if size > maxSSAPromotedStackBytes-b.ssaPromotedStackBytes {
		return false
	}

	if !canStackAllocLocalScalarArray(a) {
		return false
	}

	b.ssaPromotedStackBytes += size
	return true
}

// isScalarElement restricts promotion to pointer-free basic types,
// excluding uintptr for now.
func isScalarElement(t types.Type) bool {
	basic, ok := t.Underlying().(*types.Basic)
	if !ok || basic.Kind() == types.Uintptr {
		return false
	}

	return basic.Info()&
		(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsComplex) != 0
}
