package compiler

import (
	"go/ast"
	"slices"
	"strings"

	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

const (
	// These costs match Go's default budget and non-leaf call cost.
	// See https://go.dev/src/cmd/compile/internal/inline/inl.go.
	inlineMaxBudget     = 80
	inlineExtraCallCost = 57
)

type inlineDecision uint8

const (
	inlineUnknown inlineDecision = iota
	inlineAllowed
	inlineDisallowed
)

type inlineCost struct {
	cost     int
	decision inlineDecision
}

func hasNoInlinePragma(syntax ast.Node) bool {
	decl, ok := syntax.(*ast.FuncDecl)
	if !ok || decl.Doc == nil {
		return false
	}
	inline := inlineDefault
	for _, comment := range decl.Doc.List {
		parts := strings.Fields(comment.Text)
		if len(parts) == 0 {
			continue
		}
		switch parts[0] {
		case "//go:inline":
			if len(parts) == 1 && decl.Body != nil {
				inline = inlineHint
			}
		case "//go:noinline":
			if len(parts) == 1 {
				inline = inlineNone
			}
		case "//go:section":
			if len(parts) == 2 && decl.Body != nil {
				inline = inlineNone
			}
		}
	}
	return inline == inlineNone
}

func (c *context) inlineCost(fn *ssa.Function) inlineCost {
	if cost, ok := c.inlineCosts[fn]; ok {
		return cost
	}
	syntax := fn.Syntax()
	if fn.Origin() != nil {
		syntax = fn.Origin().Syntax()
	}
	if syntax == nil || (fn.Synthetic != "" && fn.Origin() == nil) || len(fn.Blocks) == 0 {
		return inlineCost{decision: inlineUnknown}
	}
	if hasNoInlinePragma(syntax) {
		result := inlineCost{decision: inlineDisallowed}
		c.inlineCosts[fn] = result
		return result
	}
	cost := 0
	for _, block := range fn.Blocks {
		for _, instruction := range block.Instrs {
			if _, ok := instruction.(*ssa.DebugRef); ok {
				continue
			}
			cost++
			switch instruction := instruction.(type) {
			case *ssa.Call:
				common := instruction.Common()
				if builtin, ok := common.Value.(*ssa.Builtin); ok {
					if builtin.Name() == "recover" {
						result := inlineCost{decision: inlineDisallowed}
						c.inlineCosts[fn] = result
						return result
					}
					break
				}
				// Calls are expensive because they can expose much larger call trees.
				cost += inlineExtraCallCost
			case *ssa.Defer, *ssa.Go, *ssa.RunDefers:
				result := inlineCost{decision: inlineDisallowed}
				c.inlineCosts[fn] = result
				return result
			}
			if cost > inlineMaxBudget {
				result := inlineCost{cost: cost, decision: inlineDisallowed}
				c.inlineCosts[fn] = result
				return result
			}
		}
	}
	result := inlineCost{cost: cost, decision: inlineAllowed}
	c.inlineCosts[fn] = result
	return result
}

func (c *context) hasInlineCycle(fn *ssa.Function) bool {
	if recursive, ok := c.inlineCycles[fn]; ok {
		return recursive
	}

	nextIndex := 0
	index := make(map[*ssa.Function]int)
	lowlink := make(map[*ssa.Function]int)
	onStack := make(map[*ssa.Function]bool)
	var stack []*ssa.Function

	var strongConnect func(*ssa.Function)
	strongConnect = func(current *ssa.Function) {
		index[current] = nextIndex
		lowlink[current] = nextIndex
		nextIndex++
		stack = append(stack, current)
		onStack[current] = true

		selfCall := false
		for _, block := range current.Blocks {
			for _, instruction := range block.Instrs {
				call, ok := instruction.(*ssa.Call)
				if !ok {
					continue
				}
				callee := call.Common().StaticCallee()
				if callee == nil || c.inlineCost(callee).decision != inlineAllowed {
					continue
				}
				if callee == current {
					selfCall = true
					continue
				}
				if _, done := c.inlineCycles[callee]; done {
					continue
				}
				if _, seen := index[callee]; !seen {
					strongConnect(callee)
					if lowlink[callee] < lowlink[current] {
						lowlink[current] = lowlink[callee]
					}
				} else if onStack[callee] && index[callee] < lowlink[current] {
					lowlink[current] = index[callee]
				}
			}
		}

		if lowlink[current] == index[current] {
			var component []*ssa.Function
			for {
				member := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[member] = false
				component = append(component, member)
				if member == current {
					break
				}
			}
			cyclic := len(component) > 1 || selfCall
			for _, member := range component {
				c.inlineCycles[member] = cyclic
			}
		}
	}

	strongConnect(fn)
	return c.inlineCycles[fn]
}

// hasInlineFastPath finds a wrapper with one call that returns immediately
// and another path that bypasses it. See https://go.dev/issue/48195.
func hasInlineFastPath(fn *ssa.Function) bool {
	if len(fn.Blocks) == 0 {
		return false
	}
	var callBlock *ssa.BasicBlock
	for _, block := range fn.Blocks {
		for _, instruction := range block.Instrs {
			call, ok := instruction.(*ssa.Call)
			if !ok {
				continue
			}
			if _, ok := call.Common().Value.(*ssa.Builtin); ok {
				continue
			}
			if callBlock != nil {
				return false
			}
			callBlock = block
		}
	}
	if callBlock == nil {
		return false
	}

	callReturns := false
	for _, instruction := range callBlock.Instrs {
		if _, ok := instruction.(*ssa.Return); ok {
			callReturns = true
		}
	}
	if !callReturns && len(callBlock.Succs) == 1 {
		for _, instruction := range callBlock.Succs[0].Instrs {
			if _, ok := instruction.(*ssa.Return); ok {
				callReturns = true
			}
		}
	}
	if !callReturns {
		return false
	}

	seen := make(map[*ssa.BasicBlock]bool)
	var reachesReturn func(*ssa.BasicBlock) bool
	reachesReturn = func(block *ssa.BasicBlock) bool {
		if block == callBlock || seen[block] {
			return false
		}
		seen[block] = true
		for _, instruction := range block.Instrs {
			if _, ok := instruction.(*ssa.Return); ok {
				return true
			}
		}
		for _, successor := range block.Succs {
			if reachesReturn(successor) {
				return true
			}
		}
		return false
	}
	return reachesReturn(fn.Blocks[0])
}

func (b *builder) shouldInlineCall(fn *ssa.Function) bool {
	if b.SpeedLevel < 2 {
		return false
	}
	cost := b.inlineCost(fn)
	if cost.decision != inlineAllowed || b.hasInlineCycle(fn) {
		return false
	}
	return hasInlineFastPath(fn) || slices.Contains(b.returnsInlineAllocations(fn), true)
}

func (c *context) returnsInlineAllocations(fn *ssa.Function) []bool {
	if result, ok := c.inlineAllocReturns[fn]; ok {
		return result
	}
	if fn == nil || c.inlineCost(fn).decision != inlineAllowed || c.hasInlineCycle(fn) {
		c.inlineAllocReturns[fn] = nil
		return nil
	}
	result := make([]bool, fn.Signature.Results().Len())
	var allocated func(ssa.Value) bool
	allocated = func(value ssa.Value) bool {
		switch value := value.(type) {
		case *ssa.Alloc:
			return value.Heap
		case *ssa.MakeSlice:
			return true
		case *ssa.ChangeType:
			return allocated(value.X)
		case *ssa.MakeInterface:
			return allocated(value.X)
		case *ssa.Call:
			callee := value.Common().StaticCallee()
			res := c.returnsInlineAllocations(callee)
			return len(res) > 0 && res[0]
		case *ssa.Extract:
			call, ok := value.Tuple.(*ssa.Call)
			if !ok {
				return false
			}
			callee := call.Common().StaticCallee()
			res := c.returnsInlineAllocations(callee)
			return value.Index < len(res) && res[value.Index]
		}
		return false
	}
	for _, block := range fn.Blocks {
		for _, instruction := range block.Instrs {
			if ret, ok := instruction.(*ssa.Return); ok {
				for i, value := range ret.Results {
					if i < len(result) && allocated(value) {
						result[i] = true
					}
				}
			}
		}
	}
	c.inlineAllocReturns[fn] = result
	return result
}

func (b *builder) addInlineCallSiteAttribute(call llvm.Value, fn *ssa.Function) {
	callee := call.CalledValue()
	if !callee.IsAFunction().IsNil() && !callee.GetEnumFunctionAttribute(llvm.AttributeKindID("noinline")).IsNil() {
		return
	}
	if !b.shouldInlineCall(fn) {
		return
	}
	call.AddCallSiteAttribute(-1, b.ctx.CreateEnumAttribute(
		llvm.AttributeKindID("alwaysinline"), 0))
}
