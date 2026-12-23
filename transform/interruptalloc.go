package transform

import (
	"slices"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// checkInterruptAllocs reports heap allocations that the handlers marked by
// LowerInterrupts can reach. It must run after OptimizeAllocs.
func checkInterruptAllocs(mod llvm.Module) []error {
	alloc := mod.NamedFunction("runtime.alloc")
	if alloc.IsNil() {
		return nil
	}
	c := interruptAllocChecker{
		alloc:     alloc,
		calls:     map[llvm.Value][]llvm.Value{},
		allocates: map[llvm.Value]bool{},
	}
	checked := map[llvm.Value]bool{}
	var errs []error
	for fn := range llvmutil.Functions(mod) {
		if !fn.GetStringAttributeAtIndex(-1, llvmutil.InterruptHandlerAttrName).IsNil() {
			errs = append(errs, c.check(fn, handlerName(fn), checked)...)
		}
	}
	return errs
}

type interruptAllocChecker struct {
	alloc     llvm.Value
	calls     map[llvm.Value][]llvm.Value // cache for liveCalls
	allocates map[llvm.Value]bool         // cache for canAllocate
}

// check reports each call in fn, or in a function outside the runtime that fn
// calls, that allocates directly or in the runtime.
func (c *interruptAllocChecker) check(fn llvm.Value, path string, checked map[llvm.Value]bool) []error {
	if checked[fn] {
		return nil
	}
	checked[fn] = true
	var errs []error
	for _, call := range c.liveCalls(fn) {
		callee := call.CalledValue()
		if callee == c.alloc || isRuntimeFunction(callee) {
			if c.canAllocate(callee) {
				err := errorAt(call, "heap allocation in interrupt handler "+path)
				if !slices.Contains(errs, error(err)) {
					errs = append(errs, err)
				}
			}
			continue
		}
		calleePath := path
		if callee.Name() != path { // not the method of a $bound handler
			calleePath += " -> " + callee.Name()
		}
		errs = append(errs, c.check(callee, calleePath, checked)...)
	}
	return errs
}

// canAllocate returns whether fn can reach runtime.alloc.
func (c *interruptAllocChecker) canAllocate(fn llvm.Value) bool {
	result, ok := c.allocates[fn]
	if !ok {
		result = c.reachesAlloc(fn, map[llvm.Value]bool{})
		c.allocates[fn] = result
	}
	return result
}

func (c *interruptAllocChecker) reachesAlloc(fn llvm.Value, visited map[llvm.Value]bool) bool {
	if fn == c.alloc {
		return true
	}
	if visited[fn] {
		return false
	}
	visited[fn] = true
	for _, call := range c.liveCalls(fn) {
		if c.reachesAlloc(call.CalledValue(), visited) {
			return true
		}
	}
	return false
}

// liveCalls returns the direct calls in fn, without the calls in unreachable
// blocks and in blocks that always end in a panic or a fatal error.
func (c *interruptAllocChecker) liveCalls(fn llvm.Value) []llvm.Value {
	if calls, ok := c.calls[fn]; ok || fn.IsDeclaration() {
		return calls
	}

	// Collect the reachable blocks. At -opt=0, branches on a constant remain.
	entry := fn.EntryBasicBlock()
	blocks := []llvm.BasicBlock{entry}
	seen := map[llvm.BasicBlock]bool{entry: true}
	successors := map[llvm.BasicBlock][]llvm.BasicBlock{}
	calls := map[llvm.BasicBlock][]llvm.Value{}
	fatal := map[llvm.BasicBlock]bool{}
	for i := 0; i < len(blocks); i++ {
		bb := blocks[i]
		for inst := range llvmutil.Instructions(bb) {
			if inst.IsACallInst().IsNil() && inst.IsAInvokeInst().IsNil() {
				continue
			}
			callee := inst.CalledValue()
			if callee.IsAFunction().IsNil() {
				continue // function pointer or inline assembly
			}
			calls[bb] = append(calls[bb], inst)
			if isFatalFunction(callee.Name()) {
				fatal[bb] = true
			}
		}
		successors[bb] = liveSuccessors(bb.LastInstruction())
		for _, succ := range successors[bb] {
			if !seen[succ] {
				seen[succ] = true
				blocks = append(blocks, succ)
			}
		}
	}

	// A block is also fatal when all its successors are.
	for changed := true; changed; {
		changed = false
		for _, bb := range blocks {
			if fatal[bb] || len(successors[bb]) == 0 {
				continue
			}
			allFatal := true
			for _, succ := range successors[bb] {
				allFatal = allFatal && fatal[succ]
			}
			if allFatal {
				fatal[bb] = true
				changed = true
			}
		}
	}

	var result []llvm.Value
	for _, bb := range blocks {
		if !fatal[bb] {
			result = append(result, calls[bb]...)
		}
	}
	c.calls[fn] = result
	return result
}

// liveSuccessors returns the blocks that the terminator can branch to.
func liveSuccessors(terminator llvm.Value) []llvm.BasicBlock {
	var successors []llvm.BasicBlock
	for i := 0; i < terminator.OperandsCount(); i++ {
		if op := terminator.Operand(i); op.IsBasicBlock() {
			successors = append(successors, op.AsBasicBlock())
		}
	}
	if !terminator.IsABranchInst().IsNil() && terminator.OperandsCount() == 3 {
		if cond := terminator.Operand(0).IsAConstantInt(); !cond.IsNil() {
			// The operands are the condition, the false and the true block.
			return successors[cond.ZExtValue():][:1]
		}
	}
	return successors
}

func isFatalFunction(name string) bool {
	return unwindOnlyPanics[name] || name == "runtime._panic" || name == "runtime.runtimeFatal"
}

func isRuntimeFunction(fn llvm.Value) bool {
	name := strings.TrimLeft(fn.Name(), "(*")
	return strings.HasPrefix(name, "runtime.") || strings.HasPrefix(name, "internal/task.")
}

func handlerName(fn llvm.Value) string {
	return strings.TrimSuffix(fn.Name(), "$bound")
}
