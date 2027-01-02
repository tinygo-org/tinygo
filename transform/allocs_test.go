package transform_test

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

func TestAllocs(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/allocs", func(mod llvm.Module) {
		transform.OptimizeAllocs(mod, nil, 256, false, nil)
	})
}

func TestAllocsSharedCalls(t *testing.T) {
	t.Parallel()

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("shared-calls")
	defer mod.Dispose()
	mod.SetDataLayout("e-p:64:64")
	builder := mod.NewBuilder()
	defer builder.Dispose()

	intType := ctx.Int32Type()
	ptrType := llvm.PointerType(ctx.Int8Type(), 0)
	walkType := llvm.FunctionType(intType, []llvm.Type{ptrType}, false)
	next := llvm.AddFunction(mod, "leaf", walkType)
	builder.SetInsertPointAtEnd(ctx.AddBasicBlock(next, "entry"))
	builder.CreateRet(builder.CreateLoad(intType, next.Param(0), "value"))
	for i := range 32 {
		fn := llvm.AddFunction(mod, fmt.Sprintf("walk%d", i), walkType)
		builder.SetInsertPointAtEnd(ctx.AddBasicBlock(fn, "entry"))
		first := builder.CreateCall(walkType, next, []llvm.Value{fn.Param(0)}, "first")
		second := builder.CreateCall(walkType, next, []llvm.Value{fn.Param(0)}, "second")
		builder.CreateRet(builder.CreateAdd(first, second, "sum"))
		next = fn
	}

	allocType := llvm.FunctionType(ptrType, []llvm.Type{intType, ptrType}, false)
	alloc := llvm.AddFunction(mod, "runtime.alloc", allocType)
	root := llvm.AddFunction(mod, "root", llvm.FunctionType(intType, nil, false))
	builder.SetInsertPointAtEnd(ctx.AddBasicBlock(root, "entry"))
	ptr := builder.CreateCall(allocType, alloc, []llvm.Value{llvm.ConstInt(intType, 4, false), llvm.ConstNull(ptrType)}, "ptr")
	value := builder.CreateCall(walkType, next, []llvm.Value{ptr}, "value")
	builder.CreateRet(value)

	transform.OptimizeAllocs(mod, nil, 256, false, nil)
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	if root.EntryBasicBlock().FirstInstruction().IsAAllocaInst().IsNil() || !alloc.FirstUse().IsNil() {
		t.Fatalf("shared call paths did not permit stack allocation:\n%s", root.String())
	}
}

func TestAllocsCapturesAttribute(t *testing.T) {
	t.Parallel()
	if llvm.VersionMajor < 21 {
		t.Skip("captures attribute needs LLVM 21")
	}
	for _, tc := range []struct {
		captures string
		value    uint64 // CaptureInfo::toIntValue in llvm/Support/ModRef.h
		stack    bool
	}{
		{"none", 0x00, true},
		{"address_is_null", 0x11, true},
		{"ret: address_is_null", 0x01, true},
		{"address", 0x33, false},
		{"provenance", 0xcc, false},
	} {
		t.Run(tc.captures, func(t *testing.T) {
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := ctx.NewModule("captures")
			defer mod.Dispose()
			mod.SetDataLayout("e-p:64:64")
			builder := mod.NewBuilder()
			defer builder.Dispose()

			intType := ctx.Int32Type()
			ptrType := llvm.PointerType(ctx.Int8Type(), 0)
			checkType := llvm.FunctionType(ptrType, []llvm.Type{ptrType}, false)
			check := llvm.AddFunction(mod, "check", checkType)
			check.AddAttributeAtIndex(1, ctx.CreateEnumAttribute(llvm.AttributeKindID("captures"), tc.value))

			allocType := llvm.FunctionType(ptrType, []llvm.Type{intType, ptrType}, false)
			alloc := llvm.AddFunction(mod, "runtime.alloc", allocType)
			root := llvm.AddFunction(mod, "root", llvm.FunctionType(ctx.VoidType(), nil, false))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(root, "entry"))
			ptr := builder.CreateCall(allocType, alloc, []llvm.Value{llvm.ConstInt(intType, 4, false), llvm.ConstNull(ptrType)}, "ptr")
			builder.CreateCall(checkType, check, []llvm.Value{ptr}, "")
			builder.CreateRetVoid()

			transform.OptimizeAllocs(mod, nil, 256, false, nil)
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}
			if stack := alloc.FirstUse().IsNil(); stack != tc.stack {
				t.Errorf("stack allocated = %t, want %t:\n%s", stack, tc.stack, mod.String())
			}
		})
	}
}

func TestAllocsAggregateEdges(t *testing.T) {
	t.Parallel()

	const path = "testdata/allocs-aggregate.ll"
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	transform.OptimizeAllocs(mod, nil, 256, false, nil)
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	for name, wantHeap := range map[string]bool{
		"nestedStructReturn":  true,
		"nestedArrayReturn":   true,
		"arrayOfStructReturn": true,
		"structOfArrayReturn": true,
		"singleArrayReturn":   true,
		"aggregateStore":      true,
		"pointerStore":        true,
		"aggregateCall":       true,
		"unknownCall":         true,
		"indirectCall":        true,
		"repackReturn":        true,
		"forwardReturn":       true,
		"forwardLoad":         false,
		"gepReturn":           true,
		"gepLoad":             false,
		"aggregatePhi":        true,
		"aggregateSelect":     true,
		"pointerSelectStore":  true,
		"aggregateSelectLoad": false,
		"pointerSelectLoad":   false,
		"recursiveReturn":     true,
		"recursiveLoad":       false,
		"mutualRecursiveLoad": false,
		"recursiveDiscard":    false,
		"recursiveCapture":    true,
		"recursiveSwap":       true,
		"sharedReturnLoad":    false,
		"sharedReturnEscape":  true,
		"sharedCapture":       true,
		"duplicateArguments":  true,
		"nonEscapingScalar":   false,
		"nonEscapingLoad":     false,
		"nonEscapingNilCheck": false,
		"nonEscapingDiscard":  false,
		"nonEscapingCall":     false,
		"pointerFreeStruct":   false,
		"pointerFreeArray":    false,
		"emptyPointerArray":   false,
	} {
		t.Run(name, func(t *testing.T) {
			fn := mod.NamedFunction(name)
			if fn.IsNil() {
				t.Fatal("function not found")
			}
			var heap, stack int
			for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
				for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
					if !inst.IsACallInst().IsNil() && inst.CalledValue() == mod.NamedFunction("runtime.alloc") {
						heap++
					}
					if !inst.IsAAllocaInst().IsNil() {
						stack++
					}
				}
			}
			want := 0
			if wantHeap {
				want = 1
			}
			if heap != want || stack != 1-want {
				t.Errorf("got %d heap and %d stack allocations, want %d and %d:\n%s", heap, stack, want, 1-want, fn.String())
			}
		})
	}
}

func TestAllocsRuntimePhi(t *testing.T) {
	t.Parallel()

	mod := compileGoFileForTesting(t, "../testdata/calls.go")
	defer mod.Context().Dispose()
	defer mod.Dispose()
	po := llvm.NewPassBuilderOptions()
	defer po.Dispose()
	passes := "globalopt,ipsccp,instcombine,adce,function-attrs"
	if llvm.VersionMajor >= 18 {
		passes = "globalopt,ipsccp,instcombine<no-verify-fixpoint>,adce,function-attrs"
	}
	if err := mod.RunPasses(passes, llvm.TargetMachine{}, po); err != nil {
		t.Fatal(err)
	}
	fn := mod.NamedFunction("main.phiReturnEscape")
	if fn.IsNil() {
		t.Fatal("phiReturnEscape not found")
	}
	var returnedPhi llvm.Value
	for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
		for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if !inst.IsAReturnInst().IsNil() && !inst.Operand(0).IsAPHINode().IsNil() {
				returnedPhi = inst.Operand(0)
			}
		}
	}
	if returnedPhi.IsNil() {
		t.Fatalf("runtime regression does not return a phi before escape analysis:\n%s", fn.String())
	}
	var extracted bool
	for i := 0; i < returnedPhi.IncomingCount(); i++ {
		if !returnedPhi.IncomingValue(i).IsAExtractValueInst().IsNil() {
			extracted = true
		}
	}
	if !extracted {
		t.Fatalf("returned phi does not merge an extracted aggregate:\n%s", fn.String())
	}

	transform.OptimizeAllocs(mod, nil, 256, false, nil)
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	var allocations int
	for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
		for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if !inst.IsACallInst().IsNil() && inst.CalledValue() == mod.NamedFunction("runtime.alloc") {
				allocations++
			}
		}
	}
	if allocations != 1 {
		t.Fatalf("got %d heap allocations, want 1:\n%s", allocations, fn.String())
	}
}

// Test with a Go file as input (for more accurate tests).
func TestAllocs2(t *testing.T) {
	t.Parallel()
	positions := checkAllocsInGoFile(t, "testdata/allocs2.go")

	// Render the cover report and diff it against its golden file.
	var got strings.Builder
	for _, pos := range positions {
		if line := transform.FormatAllocCover(pos); line != "" {
			got.WriteString(line)
			got.WriteByte('\n')
		}
	}
	checkGolden(t, "testdata/allocs2.out.cover", got.String())
}

// Test objects that are carried through loops, local arrays and callees.
func TestAllocsLoops(t *testing.T) {
	t.Parallel()
	checkAllocsInGoFile(t, "testdata/allocs-loops.go")
}

// checkAllocsInGoFile compares the reported heap allocations with the OUT
// comments in goFile. It returns their positions.
func checkAllocsInGoFile(t *testing.T, goFile string) []token.Position {
	t.Helper()
	mod := compileGoFileForTesting(t, goFile)

	// Make the iterator calls of range-over-func loops direct and inline them,
	// as OptimizePackage does.
	runPasses(t, mod, "ipsccp")
	runFunctionAttrs(t, mod)
	runPasses(t, mod, "cgscc(inline<only-mandatory>)")

	// Run heap to stack transform.
	type report struct {
		pos    token.Position
		reason string
	}
	var reports []report
	testdataDir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	transform.OptimizeAllocs(mod, regexp.MustCompile("."), 256, false, func(pos token.Position, reason string) {
		pos.Filename = goFile
		reason = strings.ReplaceAll(reason, testdataDir+string(filepath.Separator), "")
		reports = append(reports, report{pos, reason})
	})
	sort.Slice(reports, func(i, j int) bool { return reports[i].pos.Line < reports[j].pos.Line })

	// Load expected test output (the OUT: lines).
	testInput, err := os.ReadFile(goFile)
	if err != nil {
		t.Fatal("could not read test input:", err)
	}
	name := filepath.Base(goFile)
	var expectedTestOutput strings.Builder
	for i, line := range strings.Split(string(testInput), "\n") {
		const prefix = " // OUT: "
		if idx := strings.Index(line, prefix); idx > 0 {
			msg := line[idx+len(prefix):]
			fmt.Fprintf(&expectedTestOutput, "%s:%d: %s\n", name, i+1, msg)
		}
	}

	// Check whether the '// OUT' lines in the Go file match with the output we
	// got from the test.
	var actualTestOutput strings.Builder
	for _, r := range reports {
		fmt.Fprintf(&actualTestOutput, "%s:%d: %s\n", name, r.pos.Line, r.reason)
	}
	if actualTestOutput.String() != expectedTestOutput.String() {
		t.Errorf("expected:\n%s\nactual:\n%s", expectedTestOutput.String(), actualTestOutput.String())
	}

	positions := make([]token.Position, len(reports))
	for i, r := range reports {
		positions[i] = r.pos
	}
	return positions
}

// runFunctionAttrs runs the function-attrs pass, which is necessary for escape
// analysis.
func runFunctionAttrs(t *testing.T, mod llvm.Module) {
	t.Helper()
	passes := "function(instcombine),function-attrs"
	if llvm.VersionMajor >= 18 {
		passes = "function(instcombine<no-verify-fixpoint>),function-attrs"
	}
	runPasses(t, mod, passes)
}

func runPasses(t *testing.T, mod llvm.Module, passes string) {
	t.Helper()
	po := llvm.NewPassBuilderOptions()
	defer po.Dispose()
	if err := mod.RunPasses(passes, llvm.TargetMachine{}, po); err != nil {
		t.Errorf("failed to run passes %s: %v", passes, err)
	}
}

func TestAllocsRuntimeCallers(t *testing.T) {
	t.Parallel()

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/allocs-runtime-callers.ll")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()

	count := func(re string) (n int, reasons string) {
		transform.OptimizeAllocs(mod, regexp.MustCompile(re), 256, false, func(_ token.Position, reason string) {
			n++
			reasons += reason + "\n"
		})
		return
	}
	// The allocation is reported once at each of the two calls from main.
	n, reasons := count(`^main\.`)
	if n != 2 || !strings.Contains(reasons, "allocated in runtime.grow") {
		t.Errorf("^main\\.: got %d reports, want 2 mentioning runtime.grow:\n%s", n, reasons)
	}
	// Matching the runtime function itself still reports the allocation.
	if n, reasons = count(`^runtime\.grow$`); n != 1 || strings.Contains(reasons, "allocated in") {
		t.Errorf("^runtime.grow$: got %d reports, want 1 plain report:\n%s", n, reasons)
	}
}

func TestSmallBuffer(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/smallbuffer", func(mod llvm.Module) {
		transform.OptimizeAllocs(mod, nil, 256, true, nil)
	})
}

// Only targets with large stacks get the small buffers.
func TestSmallBufferLargeStack(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		stackSize uint64
		want      bool
	}{{8192, false}, {16384, true}} {
		ctx := llvm.NewContext()
		buf, err := llvm.NewMemoryBufferFromFile("testdata/smallbuffer.ll")
		if err != nil {
			t.Fatal(err)
		}
		mod, err := ctx.ParseIR(buf)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"runtime.free", "runtime.nilPanic"} {
			llvm.AddFunction(mod, name, llvm.FunctionType(ctx.VoidType(), []llvm.Type{llvm.PointerType(ctx.Int8Type(), 0)}, false))
		}

		errs := transform.Optimize(mod, &compileopts.Config{
			Options: &compileopts.Options{Opt: "2", StackSize: tc.stackSize},
			Target:  &compileopts.TargetSpec{},
		})
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		for fn, buffer := range map[string]string{"loopPhi": "%alloc.buffer", "stringCopy": "%string.buffer"} {
			ir := mod.NamedFunction(fn).String()
			if got := strings.Contains(ir, buffer); got != tc.want {
				t.Errorf("stack size %d: %s uses %s = %t, want %t:\n%s", tc.stackSize, fn, buffer, got, tc.want, ir)
			}
		}
		mod.Dispose()
		ctx.Dispose()
	}
}

// The lifetime of the small buffer for make must not end in the string copy
// when the slice is read afterwards. The liveness walk used to depend on the
// order of a map, so the same input gave different results from run to run.
func TestSmallBufferLifetimeOrder(t *testing.T) {
	t.Parallel()

	for i := 0; i < 30; i++ {
		mod := compileGoFileForTesting(t, "../testdata/smallbufferlifetime.go")
		po := llvm.NewPassBuilderOptions()
		passes := "globalopt,ipsccp,instcombine,adce,function-attrs"
		if llvm.VersionMajor >= 18 {
			passes = "globalopt,ipsccp,instcombine<no-verify-fixpoint>,adce,function-attrs"
		}
		if err := mod.RunPasses(passes, llvm.TargetMachine{}, po); err != nil {
			t.Fatal(err)
		}
		po.Dispose()
		transform.OptimizeStringFromBytesStack(mod)
		transform.OptimizeAllocs(mod, nil, 256, true, nil)
		if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
			t.Fatal(err)
		}

		fn := mod.NamedFunction("main.stringThenBytes")
		if fn.IsNil() {
			t.Fatal("stringThenBytes not found")
		}
		var buffers int
		for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
			for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
				if inst.IsAAllocaInst().IsNil() {
					continue
				}
				buffers++
			}
		}
		if buffers < 2 {
			t.Fatalf("expected a buffer for the make and one for the string, got %d:\n%s", buffers, fn.String())
		}
		for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
			if bb.AsValue().Name() != "string.small" {
				continue
			}
			for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
				if inst.IsACallInst().IsNil() || inst.CalledValue().Name() != "llvm.lifetime.end.p0" {
					continue
				}
				if inst.Operand(0).Name() == "alloc.buffer" {
					t.Fatalf("run %d: lifetime of alloc.buffer ends in string.small, but it is read later:\n%s", i, fn.String())
				}
			}
		}
		ctx := mod.Context()
		mod.Dispose()
		ctx.Dispose()
	}
}
