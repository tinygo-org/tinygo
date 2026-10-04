package transform

import (
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"tinygo.org/x/go-llvm"
)

func TestOptimizeGCGlobalRoots(t *testing.T) {
	t.Parallel()
	for _, used := range []bool{false, true} {
		name := "unused"
		if used {
			name = "used"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			buf, err := llvm.NewMemoryBufferFromFile("testdata/optimizer-gc-roots.ll")
			if err != nil {
				t.Fatal(err)
			}
			mod, err := ctx.ParseIR(buf)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()

			if used {
				start := mod.NamedFunction("start")
				store := llvm.NextInstruction(start.EntryBasicBlock().FirstInstruction())
				store.SetOperand(0, start.FirstParam())
			}
			config := &compileopts.Config{
				Options: &compileopts.Options{Opt: "z"},
				Target:  &compileopts.TargetSpec{},
			}
			if errs := Optimize(mod, config); len(errs) != 0 {
				t.Fatal(errs)
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}
			want := uint64(0)
			if used {
				want = 1
			}
			rootCount := mod.NamedFunction("runtime.gcGlobalRootCount")
			if rootCount.IsNil() || rootCount.FirstBasicBlock().IsNil() {
				t.Fatal("GC global roots were not generated")
			}
			count := rootCount.EntryBasicBlock().LastInstruction().Operand(0).ZExtValue()
			if count != want {
				t.Errorf("got %d global roots, want %d", count, want)
			}
			if !used && !mod.NamedGlobal("queue").IsNil() {
				t.Error("unused queue was retained")
			}
		})
	}
}

// A //go:noheap function can take the address of a local at every -opt level.
func TestOptimizeNoHeapLocals(t *testing.T) {
	t.Parallel()
	for _, opt := range []string{"0", "1", "2", "s", "z"} {
		t.Run(opt, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			buf, err := llvm.NewMemoryBufferFromFile("testdata/optimizer-noheap.ll")
			if err != nil {
				t.Fatal(err)
			}
			mod, err := ctx.ParseIR(buf)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()

			config := &compileopts.Config{
				Options: &compileopts.Options{Opt: opt},
				Target:  &compileopts.TargetSpec{},
			}
			if errs := Optimize(mod, config); len(errs) != 0 {
				t.Fatal(errs)
			}
			for _, name := range []string{"main.direct", "main.interface"} {
				if fn := mod.NamedFunction(name).String(); strings.Contains(fn, "@runtime.alloc_noheap(") {
					t.Errorf("%s allocates on the heap:\n%s", name, fn)
				}
			}
		})
	}
}

func TestBlockGlobalAllocPromotionUses(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/optimizer-alloc-uses.ll")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()

	blockGlobalAllocPromotion(mod)
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	marker := mod.NamedFunction("tinygo.gc.alloc.marker")
	if marker.IsNil() {
		t.Fatal("allocation marker was not created")
	}
	if uses := getUses(marker); len(uses) != 1 {
		t.Fatalf("got %d marker uses, want 1", len(uses))
	}
}

func TestPruneUnusedRuntimeStartup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		path        string
		wantEnabled bool
	}{
		{
			name: "unused",
			path: "testdata/runtime-startup-unused.ll",
		},
		{
			name:        "used",
			path:        "testdata/runtime-startup-used.ll",
			wantEnabled: true,
		},
		{
			name:        "referenced",
			path:        "testdata/runtime-startup-referenced.ll",
			wantEnabled: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			buf, err := llvm.NewMemoryBufferFromFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			mod, err := ctx.ParseIR(buf)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()

			if err := PrepareRuntimeStartup(mod); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"runtime.gorootEnvEnabled", "runtime.godebugEnvEnabled"} {
				if !mod.NamedFunction(name).IsNil() {
					t.Errorf("%s was not removed", name)
				}
			}
			for _, name := range []string{"test.goroot", "test.godebug"} {
				ret := mod.NamedFunction(name).EntryBasicBlock().LastInstruction()
				got := ret.Operand(0).ZExtValue() != 0
				if got != tc.wantEnabled {
					t.Errorf("%s returned %v, want %v", name, got, tc.wantEnabled)
				}
			}
		})
	}
}

func TestOptimizeInlineConstructorAllocs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		opt           string
		wantLocalHeap int
		wantEscHeap   int
		wantCtorDead  bool
	}{
		{opt: "z", wantLocalHeap: 0, wantEscHeap: 1, wantCtorDead: true},
		{opt: "0", wantLocalHeap: 1, wantEscHeap: 1, wantCtorDead: false},
	} {
		t.Run("opt="+tc.opt, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := ctx.NewModule("inline-ctor")
			defer mod.Dispose()
			mod.SetDataLayout("e-p:64:64")
			builder := mod.NewBuilder()
			defer builder.Dispose()

			intType := ctx.Int32Type()
			ptrType := llvm.PointerType(ctx.Int8Type(), 0)
			allocType := llvm.FunctionType(ptrType, []llvm.Type{intType, ptrType}, false)
			alloc := llvm.AddFunction(mod, "runtime.alloc", allocType)
			alloc.SetLinkage(llvm.ExternalLinkage)
			llvm.AddFunction(mod, "runtime.free", llvm.FunctionType(ctx.VoidType(), []llvm.Type{ptrType}, false))
			llvm.AddFunction(mod, "runtime.nilPanic", llvm.FunctionType(ctx.VoidType(), nil, false))

			pairType := ctx.StructType([]llvm.Type{ptrType, intType}, false)
			ctorType := llvm.FunctionType(pairType, []llvm.Type{intType}, false)

			// Internal multi-result constructor returning (*int32, int32).
			ctor := llvm.AddFunction(mod, "pkg.newPair", ctorType)
			ctor.SetLinkage(llvm.InternalLinkage)
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(ctor, "entry"))
			mem := builder.CreateCall(allocType, alloc, []llvm.Value{llvm.ConstInt(intType, 4, false), llvm.ConstNull(ptrType)}, "mem")
			builder.CreateStore(ctor.Param(0), mem)
			res := llvm.Undef(pairType)
			res = builder.CreateInsertValue(res, mem, 0, "")
			res = builder.CreateInsertValue(res, llvm.ConstInt(intType, 0, false), 1, "")
			builder.CreateRet(res)

			// Internal wrapper forwarding (p, err) with alwaysinline call site.
			wrap := llvm.AddFunction(mod, "pkg.wrapPair", ctorType)
			wrap.SetLinkage(llvm.InternalLinkage)
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(wrap, "entry"))
			alwaysInline := ctx.CreateEnumAttribute(llvm.AttributeKindID("alwaysinline"), 0)
			ctorCall := builder.CreateCall(ctorType, ctor, []llvm.Value{wrap.Param(0)}, "pair")
			ctorCall.AddCallSiteAttribute(-1, alwaysInline)
			builder.CreateRet(ctorCall)

			// Non-escaping caller: loads *p and returns the int32.
			localCaller := llvm.AddFunction(mod, "test.local", llvm.FunctionType(intType, []llvm.Type{intType}, false))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(localCaller, "entry"))
			localCall := builder.CreateCall(ctorType, wrap, []llvm.Value{localCaller.Param(0)}, "pair")
			localCall.AddCallSiteAttribute(-1, alwaysInline)
			localPtr := builder.CreateExtractValue(localCall, 0, "p")
			builder.CreateRet(builder.CreateLoad(intType, localPtr, "v"))

			// Escaping caller: returns p to external caller.
			escCaller := llvm.AddFunction(mod, "test.escape", llvm.FunctionType(ptrType, []llvm.Type{intType}, false))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(escCaller, "entry"))
			escCall := builder.CreateCall(ctorType, wrap, []llvm.Value{escCaller.Param(0)}, "pair")
			escCall.AddCallSiteAttribute(-1, alwaysInline)
			escPtr := builder.CreateExtractValue(escCall, 0, "p")
			builder.CreateRet(escPtr)

			config := &compileopts.Config{
				Options: &compileopts.Options{Opt: tc.opt},
				Target:  &compileopts.TargetSpec{},
			}
			if errs := Optimize(mod, config); len(errs) != 0 {
				t.Fatal(errs)
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}

			countAllocs := func(fnName string) int {
				fn := mod.NamedFunction(fnName)
				if fn.IsNil() {
					return 0
				}
				var n int
				for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
					for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
						if !inst.IsACallInst().IsNil() && inst.CalledValue() == alloc {
							n++
						}
					}
				}
				return n
			}
			if got := countAllocs("test.local"); got != tc.wantLocalHeap {
				t.Errorf("test.local heap allocs = %d, want %d", got, tc.wantLocalHeap)
			}
			if got := countAllocs("test.escape"); got != tc.wantEscHeap {
				t.Errorf("test.escape heap allocs = %d, want %d", got, tc.wantEscHeap)
			}
			if dead := mod.NamedFunction("pkg.newPair").IsNil(); dead != tc.wantCtorDead {
				t.Errorf("pkg.newPair removed = %v, want %v", dead, tc.wantCtorDead)
			}
			if !tc.wantCtorDead && countAllocs("pkg.newPair") != 1 {
				t.Errorf("pkg.newPair heap allocs = %d, want 1", countAllocs("pkg.newPair"))
			}
		})
	}
}
