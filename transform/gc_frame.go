package transform

// This file plans the shadow stack frame of a function. It picks which GC
// roots need a slot, which can share one, and where slots are written.

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// bitset is a fixed size set of root indices.
type bitset []uint64

func newBitset(n int) bitset {
	return make(bitset, (n+63)/64)
}

func (s bitset) has(i int) bool { return s[i/64]&(1<<(i%64)) != 0 }
func (s bitset) add(i int)      { s[i/64] |= 1 << (i % 64) }
func (s bitset) remove(i int)   { s[i/64] &^= 1 << (i % 64) }
func (s bitset) copyFrom(o bitset) {
	copy(s, o)
}

// union adds o to s and reports whether s changed.
func (s bitset) union(o bitset) bool {
	changed := false
	for i, w := range o {
		if s[i]|w != s[i] {
			s[i] |= w
			changed = true
		}
	}
	return changed
}

func (s bitset) subtract(o bitset) {
	for i := range s {
		s[i] &^= o[i]
	}
}

func (s bitset) count() int {
	n := 0
	for _, w := range s {
		n += bits.OnesCount64(w)
	}
	return n
}

func (s bitset) equal(o bitset) bool {
	for i := range s {
		if s[i] != o[i] {
			return false
		}
	}
	return true
}

func (s bitset) list() []int {
	var l []int
	s.forEach(func(i int) { l = append(l, i) })
	return l
}

func (s bitset) forEach(f func(int)) {
	for i, w := range s {
		for w != 0 {
			f(i*64 + bits.TrailingZeros64(w))
			w &= w - 1
		}
	}
}

type gcFrameInst struct {
	value     llvm.Value
	uses      bitset // roots used by the operands, nil if none
	defs      []int  // roots defined here
	safePoint bool
	needed    bitset // roots that must be in a slot at this safe point
	gclAfter  bitset // roots GC-live just after this safe point
}

type gcFrameBlock struct {
	bb        llvm.BasicBlock
	phis      []gcFrameInst
	insts     []gcFrameInst // non-phi instructions in order
	succs     []int
	preds     []int
	idom      int
	loopDepth int

	phiOut  bitset // roots used by phis of successors on edges from here
	liveIn  bitset
	liveOut bitset
	gclIn   bitset
	gclOut  bitset

	gclAfterPhis bitset // roots GC-live after the phis, including phi defs
}

// gcFrameLayout is the result of the analysis.
type gcFrameLayout struct {
	numSlots int
	clears   []gcFrameStore // emitted before the stores
	stores   []gcFrameStore

	// The address of the stack object is published just before escapeBefore.
	escapeBefore llvm.Value

	// Allocas that must stay in memory, see keepPointersInMemory.
	keep []llvm.Value
}

// gcFrameStore says that the pointer at path in root must be stored into slot
// just before before. A clear has no root and stores null.
type gcFrameStore struct {
	root   llvm.Value
	path   []int
	slot   int
	before llvm.Value
}

// gcFrameRoot is a pointer that may need a slot.
type gcFrameRoot struct {
	def   llvm.Value    // instruction that defines the root
	path  []int         // extractvalue indices from def to the pointer
	base  bool          // the root is a base of the merge in def
	merge *gcFrameMerge // for a base
	edge  int           // for a base, which root of each input it carries
	dead  bool          // dropped, as other roots cover the pointer
	value llvm.Value    // the base phi or select, once created
}

// gcFrameMerge is the pointer or integer at path in a phi or select.
type gcFrameMerge struct {
	inst  llvm.Value
	path  []int
	self  bool  // the merge is a root itself
	bases []int // roots that carry the roots of the inputs otherwise
}

const maxMergeBases = 4

// newGCFrameRoot returns the root for a tracked pointer. See resolveValue.
func newGCFrameRoot(value llvm.Value) gcFrameRoot {
	def, path := resolveValue(value, nil)
	return gcFrameRoot{def: def, path: path}
}

// resolveValue finds where the part of value at path comes from. It looks
// through extractvalue, insertvalue, casts and zero GEPs.
func resolveValue(value llvm.Value, path []int) (llvm.Value, []int) {
	for {
		if value.IsAInstruction().IsNil() {
			return value, path
		}
		switch value.InstructionOpcode() {
		case llvm.ExtractValue:
			var indices []int
			for _, i := range value.Indices() {
				indices = append(indices, int(i))
			}
			path = append(indices, path...)
		case llvm.InsertValue:
			indices := value.Indices()
			common := 0
			for common < len(indices) && common < len(path) && int(indices[common]) == path[common] {
				common++
			}
			switch {
			case common == len(indices):
				value, path = value.Operand(1), path[common:]
				continue
			case common == len(path):
				// The inserted value is only a part of what is asked for.
				return value, path
			}
		case llvm.BitCast:
		case llvm.GetElementPtr:
			if !hasAllZeroIndices(value) {
				return value, path
			}
		default:
			return value, path
		}
		value = value.Operand(0)
	}
}

func hasPathPrefix(path, prefix []int) bool {
	return len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix)
}

func hasAllZeroIndices(gep llvm.Value) bool {
	for i := 1; i < gep.OperandsCount(); i++ {
		index := gep.Operand(i)
		if index.IsAConstantInt().IsNil() || index.ZExtValue() != 0 {
			return false
		}
	}
	return true
}

// scalarPaths returns the extractvalue paths of all pointers and integers in
// a type.
func scalarPaths(t llvm.Type, prefix []int, paths [][]int) [][]int {
	switch t.TypeKind() {
	case llvm.PointerTypeKind, llvm.IntegerTypeKind:
		paths = append(paths, slices.Clone(prefix))
	case llvm.StructTypeKind:
		for i, field := range t.StructElementTypes() {
			paths = scalarPaths(field, append(prefix, i), paths)
		}
	case llvm.ArrayTypeKind:
		for i := range t.ArrayLength() {
			paths = scalarPaths(t.ElementType(), append(prefix, i), paths)
		}
	}
	return paths
}

// elementAt returns the type at an extractvalue path in t.
func elementAt(t llvm.Type, path []int) llvm.Type {
	for _, i := range path {
		t = elementType(t, i)
	}
	return t
}

// planGCFrame computes the shadow stack layout for the tracked pointers of fn.
// isSafePoint reports whether a call instruction may start a collection.
func planGCFrame(fn llvm.Value, tracked []llvm.Value, builder llvm.Builder, ptrType llvm.Type, isSafePoint func(llvm.Value) bool) gcFrameLayout {
	// Number the reachable blocks in reverse postorder.
	blockIndex := map[llvm.BasicBlock]int{}
	var blocks []*gcFrameBlock
	var postorder []llvm.BasicBlock
	visited := map[llvm.BasicBlock]bool{}
	type frame struct {
		bb   llvm.BasicBlock
		term llvm.Value
		next int
	}
	entry := fn.EntryBasicBlock()
	visited[entry] = true
	stack := []frame{{bb: entry, term: entry.LastInstruction()}}
	for len(stack) != 0 {
		top := &stack[len(stack)-1]
		if top.next < top.term.SuccessorsCount() {
			succ := top.term.Successor(top.next)
			top.next++
			if !visited[succ] {
				visited[succ] = true
				stack = append(stack, frame{bb: succ, term: succ.LastInstruction()})
			}
			continue
		}
		postorder = append(postorder, top.bb)
		stack = stack[:len(stack)-1]
	}
	for i := len(postorder) - 1; i >= 0; i-- {
		blockIndex[postorder[i]] = len(blocks)
		blocks = append(blocks, &gcFrameBlock{bb: postorder[i]})
	}
	for i, b := range blocks {
		term := b.bb.LastInstruction()
		for j := 0; j < term.SuccessorsCount(); j++ {
			s := blockIndex[term.Successor(j)]
			b.succs = append(b.succs, s)
			blocks[s].preds = append(blocks[s].preds, i)
		}
	}

	computeDominators(blocks)
	computeLoopDepth(blocks)

	var all []llvm.Value
	for _, b := range blocks {
		for inst := range llvmutil.Instructions(b.bb) {
			all = append(all, inst)
		}
	}

	var roots []gcFrameRoot
	type rootKey struct {
		def  llvm.Value
		path string
	}
	seen := map[rootKey]bool{}
	rootsOf := map[llvm.Value][]int{}
	addRoot := func(root gcFrameRoot) bool {
		key := rootKey{root.def, fmt.Sprint(root.path)}
		if seen[key] {
			return false
		}
		seen[key] = true
		rootsOf[root.def] = append(rootsOf[root.def], len(roots))
		roots = append(roots, root)
		return true
	}
	for _, value := range tracked {
		root := newGCFrameRoot(value)
		if !root.def.IsAInstruction().IsNil() && root.def.IsAAllocaInst().IsNil() {
			addRoot(root)
		}
	}

	// A merge is one pointer or integer in a phi or select. It starts out as
	// self if it is a pointer, which means it only merges exact values.
	var merges []*gcFrameMerge
	mergesOf := map[llvm.Value][]*gcFrameMerge{}
	for _, inst := range all {
		if op := inst.InstructionOpcode(); op != llvm.PHI && op != llvm.Select {
			continue
		}
		for _, path := range scalarPaths(inst.Type(), nil, nil) {
			self := elementAt(inst.Type(), path).TypeKind() == llvm.PointerTypeKind
			merge := &gcFrameMerge{inst: inst, path: path, self: self}
			merges = append(merges, merge)
			mergesOf[inst] = append(mergesOf[inst], merge)
		}
	}

	// derived holds the roots a value is computed from, which a use keeps live.
	// A value without any is exact. Only a slot with an exact pointer is a root.
	var rootSets, derived map[llvm.Value]bitset
	var n int
	// nodeRoots returns the roots behind the part of value at path.
	nodeRoots := func(value llvm.Value, path []int) bitset {
		value, path = resolveValue(value, path)
		nodes := mergesOf[value]
		if nodes == nil && rootSets[value] == nil {
			return derived[value]
		}
		if nodes == nil && len(path) == 0 {
			return rootSets[value]
		}
		var set bitset
		add := func(r int) {
			if set == nil {
				set = newBitset(n)
			}
			set.add(r)
		}
		for _, r := range rootsOf[value] {
			if root := &roots[r]; !root.dead && !root.base && hasPathPrefix(root.path, path) {
				add(r)
			}
		}
		for _, merge := range nodes {
			if !merge.self && hasPathPrefix(merge.path, path) {
				for _, r := range merge.bases {
					add(r)
				}
			}
		}
		return set
	}
	operandRoots := func(op llvm.Value) bitset {
		return nodeRoots(op, nil)
	}
	// mergeInputs calls f for the inputs of a merge. The block is the
	// predecessor for a phi.
	mergeInputs := func(merge *gcFrameMerge, f func(value llvm.Value, pred llvm.BasicBlock)) {
		inst := merge.inst
		if inst.IsAPHINode().IsNil() {
			f(inst.Operand(1), llvm.BasicBlock{})
			f(inst.Operand(2), llvm.BasicBlock{})
			return
		}
		for i := 0; i < inst.IncomingCount(); i++ {
			if pred := inst.IncomingBlock(i); visited[pred] {
				f(inst.IncomingValue(i), pred)
			}
		}
	}
	// A self merge is its own root, so its inputs can die there. Any other
	// merge gets bases, which are merges of the roots of its inputs.
	for {
		n = len(roots)
		rootSets = map[llvm.Value]bitset{}
		for i, root := range roots {
			if root.dead || root.base {
				continue
			}
			if rootSets[root.def] == nil {
				rootSets[root.def] = newBitset(n)
			}
			rootSets[root.def].add(i)
		}
		derived = map[llvm.Value]bitset{}
		for changed := true; changed; {
			changed = false
			for _, inst := range all {
				if op := inst.InstructionOpcode(); op == llvm.PHI || op == llvm.Select {
					continue
				}
				for _, op := range derivationOperands(inst) {
					o := operandRoots(op)
					if o == nil {
						continue
					}
					if derived[inst] == nil {
						derived[inst] = newBitset(n)
					}
					if derived[inst].union(o) {
						changed = true
					}
				}
			}
		}
		inexact := func(value llvm.Value, path []int) bool {
			value, path = resolveValue(value, path)
			for _, merge := range mergesOf[value] {
				if !merge.self && hasPathPrefix(merge.path, path) {
					return true
				}
			}
			return mergesOf[value] == nil && derived[value] != nil
		}

		// A merge with an inexact input is no longer self and loses its root.
		grew := false
		for _, merge := range merges {
			if !merge.self {
				continue
			}
			mergeInputs(merge, func(value llvm.Value, pred llvm.BasicBlock) {
				merge.self = merge.self && !inexact(value, merge.path)
			})
			if merge.self {
				continue
			}
			for _, r := range rootsOf[merge.inst] {
				if slices.Equal(roots[r].path, merge.path) {
					roots[r].dead = true
				}
			}
			grew = true
		}
		if grew {
			continue
		}

		// A tracked value that is derived from other roots is covered by them.
		for i := range roots {
			root := &roots[i]
			if !root.dead && !root.base && mergesOf[root.def] == nil && derived[root.def] != nil {
				root.dead = true
				grew = true
			}
		}
		if grew {
			continue
		}

		// Count the roots of the inputs first, as new roots change the sets.
		needs := make([]int, len(merges))
		for i, merge := range merges {
			mergeInputs(merge, func(value llvm.Value, pred llvm.BasicBlock) {
				if o := nodeRoots(value, merge.path); o != nil {
					needs[i] = max(needs[i], o.count())
				}
			})
		}
		for i, merge := range merges {
			need := needs[i]
			if merge.self {
				// A self merge of roots is a root, also if it was not tracked.
				if need != 0 && addRoot(gcFrameRoot{def: merge.inst, path: merge.path}) {
					grew = true
				}
				continue
			}
			// Only integer arithmetic on several pointers can need more and
			// more bases. A uintptr keeps nothing alive, so there is a limit.
			for len(merge.bases) < min(need, maxMergeBases) {
				roots = append(roots, gcFrameRoot{def: merge.inst, base: true, merge: merge, edge: len(merge.bases)})
				merge.bases = append(merge.bases, len(roots)-1)
				grew = true
			}
		}
		if !grew {
			break
		}
	}

	// rootValue returns the pointer of a root, for use just before before.
	var rootValue func(r int, before llvm.Value) llvm.Value
	rootValue = func(r int, before llvm.Value) llvm.Value {
		root := &roots[r]
		if !root.base {
			value := root.def
			builder.SetInsertPointBefore(before)
			for _, index := range root.path {
				value = builder.CreateExtractValue(value, index, "")
			}
			return value
		}
		if !root.value.IsNil() {
			return root.value
		}
		// inputValue returns the root of an input that this base carries.
		inputValue := func(input, before llvm.Value) llvm.Value {
			value := llvm.ConstNull(ptrType)
			if o := nodeRoots(input, root.merge.path); o != nil {
				edge := 0
				o.forEach(func(in int) {
					if edge == root.edge {
						value = rootValue(in, before)
					}
					edge++
				})
			}
			return value
		}
		inst := root.def
		if inst.IsAPHINode().IsNil() {
			// The base is created first, as its inputs may depend on it.
			null := llvm.ConstNull(ptrType)
			builder.SetInsertPointBefore(llvm.NextInstruction(inst))
			root.value = builder.CreateSelect(inst.Operand(0), null, null, "gc.base")
			root.value.SetOperand(1, inputValue(inst.Operand(1), inst))
			root.value.SetOperand(2, inputValue(inst.Operand(2), inst))
			return root.value
		}
		builder.SetInsertPointBefore(inst)
		root.value = builder.CreatePHI(ptrType, "gc.base")
		var values []llvm.Value
		var preds []llvm.BasicBlock
		// A block with several edges to the phi must give the same value.
		byPred := map[llvm.BasicBlock]llvm.Value{}
		for i := 0; i < inst.IncomingCount(); i++ {
			pred := inst.IncomingBlock(i)
			value, ok := byPred[pred]
			if !ok {
				value = llvm.ConstNull(ptrType)
				if visited[pred] {
					value = inputValue(inst.IncomingValue(i), pred.LastInstruction())
				}
				byPred[pred] = value
			}
			values = append(values, value)
			preds = append(preds, pred)
		}
		root.value.AddIncoming(values, preds)
		return root.value
	}

	// Gather per-instruction uses and defs.
	usesOf := func(inst llvm.Value, ops int) bitset {
		var s bitset
		for i := 0; i < ops; i++ {
			o := operandRoots(inst.Operand(i))
			if o == nil {
				continue
			}
			if s == nil {
				s = newBitset(n)
			}
			s.union(o)
		}
		return s
	}
	pinned := newBitset(n)
	var keep []llvm.Value
	inCycle := map[llvm.BasicBlock]bool{}
	repeats := func(r int) bool {
		bb := roots[r].def.InstructionParent()
		cyclic, ok := inCycle[bb]
		if !ok {
			cyclic = bb.InCycle()
			inCycle[bb] = cyclic
		}
		return cyclic
	}
	for _, b := range blocks {
		b.phiOut = newBitset(n)
		b.liveIn = newBitset(n)
		b.liveOut = newBitset(n)
		b.gclIn = newBitset(n)
		b.gclOut = newBitset(n)
		for inst := range llvmutil.Instructions(b.bb) {
			fi := gcFrameInst{value: inst}
			if set := rootSets[inst]; set != nil {
				set.forEach(func(r int) { fi.defs = append(fi.defs, r) })
			}
			for _, merge := range mergesOf[inst] {
				fi.defs = append(fi.defs, merge.bases...)
			}
			if !inst.IsAPHINode().IsNil() {
				b.phis = append(b.phis, fi)
				continue
			}
			ops := inst.OperandsCount()
			if !inst.IsACallInst().IsNil() {
				fi.safePoint = isSafePoint(inst)
			}
			fi.uses = usesOf(inst, ops)
			if !inst.IsAStoreInst().IsNil() {
				bases := pointerBases(inst.Operand(1))
				o := operandRoots(inst.Operand(0))
				switch {
				case o == nil || !slices.ContainsFunc(bases, isAlloca):
				case slices.ContainsFunc(o.list(), repeats):
					// A slot holds one value, but a root defined in a loop
					// can store many, so the alloca has to hold them.
					keep = append(keep, bases...)
				default:
					pinned.union(o)
				}
			}
			b.insts = append(b.insts, fi)
		}
	}
	for _, b := range blocks {
		for _, phi := range b.phis {
			for i := 0; i < phi.value.IncomingCount(); i++ {
				pred, ok := blockIndex[phi.value.IncomingBlock(i)]
				if !ok {
					continue // unreachable predecessor
				}
				if o := operandRoots(phi.value.IncomingValue(i)); o != nil {
					blocks[pred].phiOut.union(o)
				}
			}
		}
	}

	// Later passes may promote such an alloca to registers. Roots stored in
	// one get their own slot below instead of taking part in the liveness.
	for _, b := range blocks {
		for i := range b.insts {
			if b.insts[i].uses != nil {
				b.insts[i].uses.subtract(pinned)
			}
		}
		b.phiOut.subtract(pinned)
	}

	// Liveness of the roots.
	tmp := newBitset(n)
	for changed := true; changed; {
		changed = false
		for i := len(blocks) - 1; i >= 0; i-- {
			b := blocks[i]
			tmp.copyFrom(b.phiOut)
			for _, s := range b.succs {
				tmp.union(blocks[s].liveIn)
			}
			b.liveOut.copyFrom(tmp)
			for j := len(b.insts) - 1; j >= 0; j-- {
				inst := &b.insts[j]
				for _, d := range inst.defs {
					tmp.remove(d)
				}
				if inst.uses != nil {
					tmp.union(inst.uses)
				}
			}
			for _, phi := range b.phis {
				for _, d := range phi.defs {
					tmp.remove(d)
				}
			}
			if !tmp.equal(b.liveIn) {
				b.liveIn.copyFrom(tmp)
				changed = true
			}
		}
	}

	// A root is needed at a safe point if it is live just before the call.
	// That includes the call operands, as callees do not root their parameters.
	// Only the first and last block in dominator tree order are kept. Their
	// common dominator is that of all safe points that need the root.
	domOrder := dominatorTreeOrder(blocks)
	neededFirst := make([]int, n)
	neededLast := make([]int, n)
	for i := range neededFirst {
		neededFirst[i], neededLast[i] = -1, -1
	}
	for bi, b := range blocks {
		tmp.copyFrom(b.liveOut)
		for j := len(b.insts) - 1; j >= 0; j-- {
			inst := &b.insts[j]
			for _, d := range inst.defs {
				tmp.remove(d)
			}
			if inst.uses != nil {
				tmp.union(inst.uses)
			}
			if inst.safePoint {
				inst.needed = newBitset(n)
				inst.needed.copyFrom(tmp)
				inst.needed.forEach(func(r int) {
					if neededFirst[r] < 0 || domOrder[bi] < domOrder[neededFirst[r]] {
						neededFirst[r] = bi
					}
					if neededLast[r] < 0 || domOrder[bi] > domOrder[neededLast[r]] {
						neededLast[r] = bi
					}
				})
			}
		}
	}

	// A root is GC-live while it is live and a later safe point still needs it.
	for changed := true; changed; {
		changed = false
		for i := len(blocks) - 1; i >= 0; i-- {
			b := blocks[i]
			clear(tmp)
			for _, s := range b.succs {
				tmp.union(blocks[s].gclIn)
			}
			b.gclOut.copyFrom(tmp)
			for j := len(b.insts) - 1; j >= 0; j-- {
				inst := &b.insts[j]
				for _, d := range inst.defs {
					tmp.remove(d)
				}
				if inst.safePoint {
					tmp.union(inst.needed)
				}
			}
			for _, phi := range b.phis {
				for _, d := range phi.defs {
					tmp.remove(d)
				}
			}
			if !tmp.equal(b.gclIn) {
				b.gclIn.copyFrom(tmp)
				changed = true
			}
		}
	}

	// Two roots interfere when one is GC-live just after the other is
	// defined. For SSA values that is the same as their ranges overlapping.
	interfere := make([]bitset, n)
	for i := range interfere {
		interfere[i] = newBitset(n)
	}
	addInterference := func(r int, live bitset) {
		if neededFirst[r] < 0 {
			return
		}
		live.forEach(func(o int) {
			if o != r {
				interfere[r].add(o)
				interfere[o].add(r)
			}
		})
	}
	defBlock := make([]int, n)
	defOrder := make([]int, 0, n) // roots in dominance order
	for i := range defBlock {
		defBlock[i] = -1
	}
	for bi, b := range blocks {
		for _, phi := range b.phis {
			for _, d := range phi.defs {
				defBlock[d] = bi
				defOrder = append(defOrder, d)
			}
		}
		for _, inst := range b.insts {
			for _, d := range inst.defs {
				defBlock[d] = bi
				defOrder = append(defOrder, d)
			}
		}
		tmp.copyFrom(b.gclOut)
		for j := len(b.insts) - 1; j >= 0; j-- {
			inst := &b.insts[j]
			if inst.safePoint {
				inst.gclAfter = slices.Clone(tmp)
			}
			for _, d := range inst.defs {
				addInterference(d, tmp)
			}
			for _, d := range inst.defs {
				tmp.remove(d)
			}
			if inst.safePoint {
				tmp.union(inst.needed)
			}
		}
		b.gclAfterPhis = slices.Clone(tmp)
		for _, phi := range b.phis {
			for _, d := range phi.defs {
				addInterference(d, tmp)
			}
		}
	}

	// Place one store per root.
	storeBefore := make([]llvm.Value, n)
	for _, r := range defOrder {
		if neededFirst[r] < 0 {
			continue
		}
		target := intersectDom(blocks, neededFirst[r], neededLast[r])
		best := target
		for b := target; b != defBlock[r]; {
			if b == 0 {
				panic("gc: safe point not dominated by the root it needs")
			}
			b = blocks[b].idom
			if blocks[b].loopDepth < blocks[best].loopDepth {
				best = b
			}
		}
		var before llvm.Value
		if best == defBlock[r] {
			before = llvm.NextInstruction(roots[r].def)
		} else {
			before = blocks[best].bb.FirstInstruction()
		}
		for !before.IsAPHINode().IsNil() {
			before = llvm.NextInstruction(before)
		}
		storeBefore[r] = before
	}

	// Colour the roots in dominance order, which is optimal for SSA ranges.
	slot := make([]int, n)
	for i := range slot {
		slot[i] = -1
	}
	numSlots := 0
	for _, r := range defOrder {
		if neededFirst[r] < 0 {
			continue
		}
		var used []bool
		interfere[r].forEach(func(o int) {
			if slot[o] >= 0 {
				for len(used) <= slot[o] {
					used = append(used, false)
				}
				used[slot[o]] = true
			}
		})
		c := 0
		for c < len(used) && used[c] {
			c++
		}
		slot[r] = c
		numSlots = max(numSlots, c+1)
	}

	layout := gcFrameLayout{keep: keep}
	for _, r := range defOrder {
		if slot[r] < 0 {
			continue
		}
		store := gcFrameStore{root: roots[r].def, path: roots[r].path, slot: slot[r], before: storeBefore[r]}
		if roots[r].base {
			store.root = rootValue(r, storeBefore[r])
		}
		layout.stores = append(layout.stores, store)
	}
	hasSafePoint := false
	for _, b := range blocks {
		for _, inst := range b.insts {
			hasSafePoint = hasSafePoint || inst.safePoint
		}
	}
	pinnedFrom := numSlots
	for _, r := range defOrder {
		if !pinned.has(r) || !hasSafePoint {
			continue
		}
		before := llvm.NextInstruction(roots[r].def)
		for !before.IsAPHINode().IsNil() {
			before = llvm.NextInstruction(before)
		}
		store := gcFrameStore{root: roots[r].def, path: roots[r].path, slot: numSlots, before: before}
		if roots[r].base {
			store.root = rootValue(r, before)
		}
		layout.stores = append(layout.stores, store)
		numSlots++
	}
	layout.numSlots = numSlots
	if numSlots == 0 {
		return layout
	}

	// Publish the stack object where all safe points are still ahead, outside
	// any loop. Paths that never reach a safe point then skip it.
	push := -1
	for bi, b := range blocks {
		for _, inst := range b.insts {
			if inst.safePoint {
				if push < 0 {
					push = bi
				} else {
					push = intersectDom(blocks, push, bi)
				}
				break
			}
		}
	}
	for b := push; b != 0; {
		b = blocks[b].idom
		if blocks[b].loopDepth < blocks[push].loopDepth {
			push = b
		}
	}
	layout.escapeBefore = blocks[push].insts[0].value

	layout.clears = planGCFrameClears(blocks, slot, numSlots, pinnedFrom, layout.stores, push)
	return layout
}

// planGCFrameClears returns null stores for slots whose root has died, where
// a safe point could still see the slot before it is written again.
func planGCFrameClears(blocks []*gcFrameBlock, slot []int, numSlots, pinnedFrom int, stores []gcFrameStore, push int) []gcFrameStore {
	type pos struct{ block, inst int }
	position := map[llvm.Value]pos{}
	for bi, b := range blocks {
		for j, inst := range b.insts {
			position[inst.value] = pos{bi, j}
		}
	}
	storedBefore := map[pos][]int{}
	for _, store := range stores {
		p := position[store.before]
		storedBefore[p] = append(storedBefore[p], store.slot)
	}

	// A slot is exposed where a safe point can be reached before a store to
	// it. Clears go before the stores at the same instruction.
	expIn := make([]bitset, len(blocks))
	for i := range expIn {
		expIn[i] = newBitset(numSlots)
	}
	all := newBitset(numSlots)
	for i := range numSlots {
		all.add(i)
	}
	tmp := newBitset(numSlots)
	walk := func(bi int, visit func(j int, exposed bitset)) {
		b := blocks[bi]
		clear(tmp)
		for _, s := range b.succs {
			tmp.union(expIn[s])
		}
		for j := len(b.insts) - 1; j >= 0; j-- {
			if b.insts[j].safePoint {
				tmp.copyFrom(all)
			}
			for _, s := range storedBefore[pos{bi, j}] {
				tmp.remove(s)
			}
			if visit != nil {
				visit(j, tmp)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for i := len(blocks) - 1; i >= 0; i-- {
			walk(i, nil)
			if !tmp.equal(expIn[i]) {
				expIn[i].copyFrom(tmp)
				changed = true
			}
		}
	}

	// Clear after the last safe point that needs a root, and at the start of
	// a successor the root is not GC-live into unless the slot is reused there.
	want := map[pos]bitset{}
	addWant := func(p pos, s int) {
		if want[p] == nil {
			want[p] = newBitset(numSlots)
		}
		want[p].add(s)
	}
	for bi, b := range blocks {
		for j, inst := range b.insts {
			if !inst.safePoint {
				continue
			}
			inst.needed.forEach(func(r int) {
				if slot[r] >= 0 && !inst.gclAfter.has(r) {
					addWant(pos{bi, j + 1}, slot[r])
				}
			})
		}
		for _, si := range b.succs {
			succ := blocks[si]
			busy := newBitset(numSlots)
			succ.gclAfterPhis.forEach(func(r int) {
				if slot[r] >= 0 {
					busy.add(slot[r])
				}
			})
			b.gclOut.forEach(func(r int) {
				if slot[r] >= 0 && !succ.gclIn.has(r) && !busy.has(slot[r]) {
					addWant(pos{si, 0}, slot[r])
				}
			})
		}
	}
	// Slots hold stale stack contents until the stack object is published. A
	// pinned slot may be stored before that, so it is cleared at entry.
	for s := range numSlots {
		if s < pinnedFrom {
			addWant(pos{push, 0}, s)
		} else {
			addWant(pos{0, 0}, s)
		}
	}

	var clears []gcFrameStore
	for bi := range blocks {
		walk(bi, func(j int, exposed bitset) {
			w := want[pos{bi, j}]
			if w == nil {
				return
			}
			w.forEach(func(s int) {
				if exposed.has(s) {
					clears = append(clears, gcFrameStore{slot: s, before: blocks[bi].insts[j].value})
				}
			})
		})
	}
	return clears
}

// Opcodes missing from the bindings, from llvm-c/Core.h.
const (
	opAddrSpaceCast llvm.Opcode = 60
	opFreeze        llvm.Opcode = 68
	opPtrToAddr     llvm.Opcode = 69 // LLVM 22 and later
)

// pointerBases returns the values ptr may point into, looking through GEPs,
// casts, phis and selects.
func pointerBases(ptr llvm.Value) []llvm.Value {
	var bases []llvm.Value
	var seen map[llvm.Value]bool
	work := []llvm.Value{ptr}
	for len(work) != 0 {
		ptr = work[len(work)-1]
		work = work[:len(work)-1]
		switch {
		case !ptr.IsAGetElementPtrInst().IsNil(), !ptr.IsABitCastInst().IsNil():
			work = append(work, ptr.Operand(0))
		case !ptr.IsAInstruction().IsNil() && ptr.InstructionOpcode() == opAddrSpaceCast:
			work = append(work, ptr.Operand(0))
		case !ptr.IsAPHINode().IsNil(), !ptr.IsASelectInst().IsNil():
			if seen == nil {
				seen = map[llvm.Value]bool{}
			}
			if !seen[ptr] {
				seen[ptr] = true
				work = append(work, derivationOperands(ptr)...)
			}
		default:
			bases = append(bases, ptr)
		}
	}
	return bases
}

func isAlloca(value llvm.Value) bool {
	return !value.IsAAllocaInst().IsNil()
}

// derivationOperands returns the operands a value may be derived from, so that
// a use of the value is a use of the roots behind these operands.
func derivationOperands(inst llvm.Value) []llvm.Value {
	switch inst.InstructionOpcode() {
	case llvm.GetElementPtr, llvm.BitCast, opAddrSpaceCast, llvm.PtrToInt,
		opPtrToAddr, llvm.IntToPtr, opFreeze, llvm.ZExt, llvm.SExt, llvm.Trunc:
		return []llvm.Value{inst.Operand(0)}
	case llvm.PHI:
		ops := make([]llvm.Value, inst.IncomingCount())
		for i := range ops {
			ops[i] = inst.IncomingValue(i)
		}
		return ops
	case llvm.Select:
		return []llvm.Value{inst.Operand(1), inst.Operand(2)}
	case llvm.ExtractValue, llvm.ExtractElement:
		if inst.Type().TypeKind() == llvm.IntegerTypeKind {
			// Lengths and other integers in aggregates.
			return nil
		}
		return []llvm.Value{inst.Operand(0)}
	case llvm.InsertValue, llvm.InsertElement:
		return []llvm.Value{inst.Operand(0), inst.Operand(1)}
	case llvm.Add, llvm.Sub, llvm.Mul, llvm.And, llvm.Or, llvm.Xor,
		llvm.Shl, llvm.LShr, llvm.AShr:
		return []llvm.Value{inst.Operand(0), inst.Operand(1)}
	case llvm.Call:
		// Intrinsics such as llvm.ptrmask return a pointer into an argument.
		callee := inst.CalledValue()
		if callee.IsAFunction().IsNil() || !strings.HasPrefix(callee.Name(), "llvm.") {
			return nil
		}
		ops := make([]llvm.Value, inst.OperandsCount()-1)
		for i := range ops {
			ops[i] = inst.Operand(i)
		}
		return ops
	}
	return nil
}

// computeDominators fills in idom for blocks in reverse postorder, using the
// algorithm by Cooper, Harvey and Kennedy.
func computeDominators(blocks []*gcFrameBlock) {
	for _, b := range blocks {
		b.idom = -1
	}
	blocks[0].idom = 0
	for changed := true; changed; {
		changed = false
		for i := 1; i < len(blocks); i++ {
			newIdom := -1
			for _, p := range blocks[i].preds {
				if blocks[p].idom < 0 {
					continue
				}
				if newIdom < 0 {
					newIdom = p
				} else {
					newIdom = intersectDom(blocks, p, newIdom)
				}
			}
			if blocks[i].idom != newIdom {
				blocks[i].idom = newIdom
				changed = true
			}
		}
	}
}

// dominatorTreeOrder numbers the blocks in a preorder walk of the dominator
// tree.
func dominatorTreeOrder(blocks []*gcFrameBlock) []int {
	children := make([][]int, len(blocks))
	for i := 1; i < len(blocks); i++ {
		children[blocks[i].idom] = append(children[blocks[i].idom], i)
	}
	order := make([]int, len(blocks))
	next := 0
	stack := []int{0}
	for len(stack) != 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		order[b] = next
		next++
		stack = append(stack, children[b]...)
	}
	return order
}

// intersectDom returns the nearest common dominator of blocks a and b.
func intersectDom(blocks []*gcFrameBlock, a, b int) int {
	for a != b {
		for a > b {
			a = blocks[a].idom
		}
		for b > a {
			b = blocks[b].idom
		}
	}
	return a
}

func dominates(blocks []*gcFrameBlock, a, b int) bool {
	for b > a {
		b = blocks[b].idom
	}
	return a == b
}

// computeLoopDepth counts the natural loops each block is part of. The depth
// only steers store placement, so irreducible cycles need no special care.
func computeLoopDepth(blocks []*gcFrameBlock) {
	for h := range blocks {
		var latches []int
		for _, p := range blocks[h].preds {
			if dominates(blocks, h, p) {
				latches = append(latches, p)
			}
		}
		if len(latches) == 0 {
			continue
		}
		inLoop := map[int]bool{h: true}
		worklist := latches
		for len(worklist) != 0 {
			b := worklist[len(worklist)-1]
			worklist = worklist[:len(worklist)-1]
			if inLoop[b] {
				continue
			}
			inLoop[b] = true
			worklist = append(worklist, blocks[b].preds...)
		}
		for b := range inLoop {
			blocks[b].loopDepth++
		}
	}
}
