package interp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/internal/ir"
	"tinygo.org/x/go-llvm"
)

func TestInterp(t *testing.T) {
	matches, err := filepath.Glob("testdata/*.out.ll")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no test cases found in testdata")
	}
	for _, match := range matches {
		name := strings.TrimSuffix(filepath.Base(match), ".out.ll")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runTest(t, "testdata/"+name)
		})
	}
}

func TestInterpFunctionUsageAttributes(t *testing.T) {
	for _, wholeProgram := range []bool{false, true} {
		name := "package"
		if wholeProgram {
			name = "program"
		}
		t.Run(name, func(t *testing.T) {
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := ctx.NewModule("test")
			defer mod.Dispose()
			mod.SetDataLayout("e-p:64:64-i64:64-n8:16:32:64")
			builder := mod.NewBuilder()
			defer builder.Dispose()
			typ := llvm.FunctionType(ctx.VoidType(), nil, false)
			helper := llvm.AddFunction(mod, "helper", typ)
			helper.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Alpha Beta"))
			helper.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-structof", ""))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(helper, "entry"))
			builder.CreateRetVoid()
			dead := llvm.AddFunction(mod, "dead", typ)
			dead.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Unused"))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(dead, "entry"))
			builder.CreateRetVoid()
			init := llvm.AddFunction(mod, "example.init", typ)
			init.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method", ""))
			init.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Zeta Alpha"))
			init.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-makefunc", ""))
			init.AddFunctionAttr(ctx.CreateStringAttribute("unrelated", ""))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(init, "entry"))
			builder.CreateCall(typ, helper, nil, "")
			builder.CreateRetVoid()
			resultName := init.Name()
			if wholeProgram {
				initAll := llvm.AddFunction(mod, "runtime.initAll", typ)
				initAll.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Gamma"))
				other := llvm.AddFunction(mod, "other.init", typ)
				other.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Delta Alpha"))
				builder.SetInsertPointAtEnd(ctx.AddBasicBlock(other, "entry"))
				builder.CreateRetVoid()
				builder.SetInsertPointAtEnd(ctx.AddBasicBlock(initAll, "entry"))
				builder.CreateCall(typ, init, nil, "")
				builder.CreateCall(typ, other, nil, "")
				builder.CreateRetVoid()
				resultName = initAll.Name()
				if err := Run(mod, time.Second, DefaultMaxInterpBlockEntries, false); err != nil {
					t.Fatal(err)
				}
			} else if err := RunFunc(init, time.Second, DefaultMaxInterpBlockEntries, false); err != nil {
				t.Fatal(err)
			}
			result := mod.NamedFunction(resultName)
			methodNames := "Alpha Beta Zeta"
			if wholeProgram {
				methodNames = "Alpha Beta Delta Gamma Zeta"
			}
			for kind, want := range map[string]string{
				"tinygo-reflect-method":       "",
				"tinygo-reflect-method-names": methodNames,
				"tinygo-reflect-makefunc":     "",
				"tinygo-reflect-structof":     "",
			} {
				attr := result.GetStringAttributeAtIndex(-1, kind)
				if attr.IsNil() {
					t.Errorf("lost %s", kind)
				} else if got := attr.GetStringValue(); got != want {
					t.Errorf("%s = %q, want %q", kind, got, want)
				}
			}
			if !result.GetStringAttributeAtIndex(-1, "unrelated").IsNil() {
				t.Error("copied an unrelated attribute")
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func runTest(t *testing.T, pathPrefix string) {
	// Read the input IR.
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile(pathPrefix + ".ll")
	if err != nil {
		t.Fatalf("could not read file %s: %v", pathPrefix+".ll", err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatalf("could not load module:\n%v", err)
	}
	defer mod.Dispose()

	// Perform the transform.
	err = Run(mod, 10*time.Minute, DefaultMaxInterpBlockEntries, false)
	if err != nil {
		if err, match := err.(*Error); match {
			println(err.Error())
			if len(err.Inst) != 0 {
				println(err.Inst)
			}
			if len(err.Traceback) > 0 {
				println("\ntraceback:")
				for _, line := range err.Traceback {
					println(line.Pos.String() + ":")
					println(line.Inst)
				}
			}
		}
		t.Fatal(err)
	}

	// To be sure, verify that the module is still valid.
	if llvm.VerifyModule(mod, llvm.PrintMessageAction) != nil {
		t.FailNow()
	}

	// Run some cleanup passes to get easy-to-read outputs.
	to := llvm.NewPassBuilderOptions()
	defer to.Dispose()
	mod.RunPasses("globalopt,dse,adce", llvm.TargetMachine{}, to)

	// Read the expected output IR.
	out, err := os.ReadFile(pathPrefix + ".out.ll")
	if err != nil {
		t.Fatalf("could not read output file %s: %v", pathPrefix+".out.ll", err)
	}

	// See whether the transform output matches with the expected output IR.
	expected := string(out)
	actual := mod.String()
	if diff := ir.Diff(expected, actual); diff != "" {
		t.Errorf("output does not match expected output:\n%s", diff)
	}
}

// TestInterpLargeArray checks that a large global written by an init function
// is serialized in linear time. It used to take about half an hour.
func TestInterpLargeArray(t *testing.T) {
	t.Parallel()
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/largearray.ll")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()

	start := time.Now()
	if err := Run(mod, 10*time.Minute, DefaultMaxInterpBlockEntries, false); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("interp took %v", d)
	}

	init := mod.NamedGlobal("lut").Initializer()
	plane := init.Operand(0)
	if !plane.IsConstantString() {
		t.Fatal("first plane is not a byte array")
	}
	got := plane.ConstGetAsString()
	if len(got) != 0x110000 || got[0] != 1 || got[767] != 2 || strings.Trim(got[1:767]+got[768:], "\x00") != "" {
		t.Error("first plane holds the wrong bytes")
	}
	if !init.Operand(1).IsNull() {
		t.Error("second plane is not zero")
	}
}

// TestInterpPartialPointer checks that a global which holds part of a pointer
// is reported as an error instead of being written out as zero.
func TestInterpPartialPointer(t *testing.T) {
	t.Parallel()
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/partialpointer.ll")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()

	if err := Run(mod, 10*time.Minute, DefaultMaxInterpBlockEntries, false); err != errUnsupportedInst {
		t.Errorf("expected %v, got %v", errUnsupportedInst, err)
	}
}

// TestInterpRollbackReason checks that the error that makes interp roll back
// names its cause and the function being interpreted.
func TestInterpRollbackReason(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "rollback.ll")
	ir := `target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"

define i64 @fill(i64 %n) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %next = add i64 %i, 1
  %done = icmp eq i64 %next, %n
  br i1 %done, label %exit, label %loop
exit:
  ret i64 %next
}
`
	if err := os.WriteFile(path, []byte(ir), 0o666); err != nil {
		t.Fatal(err)
	}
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

	r := newRunner(mod, time.Minute, 10, false)
	defer r.dispose()
	_, _, runErr := r.run(r.getFunction(mod.NamedFunction("fill")), []value{literalValue{uint64(100)}}, nil, nil, 0)
	if runErr == nil {
		t.Fatal("expected the loop limit to stop interpretation")
	}
	if !isRecoverableError(runErr.Err) {
		t.Errorf("expected a recoverable error, got %v", runErr.Err)
	}
	if want := ": interp: loop ran too many iterations (in fill)"; !strings.HasSuffix(runErr.Error(), want) {
		t.Errorf("expected an error ending in %q, got %q", want, runErr.Error())
	}
}

func TestInterpFunnelShift(t *testing.T) {
	for _, tc := range []struct {
		name         string
		op           string
		width        int
		a, b, c      string
		want         uint64
		runtime      bool
		expectFolded bool
	}{
		{"fshl_i8_rot", "fshl", 8, "129", "129", "1", 0x03, false, true},
		{"fshl_i8_concat", "fshl", 8, "18", "52", "4", 0x23, false, true},
		{"fshl_i8_zero", "fshl", 8, "18", "52", "0", 0x12, false, true},
		{"fshl_i8_mod", "fshl", 8, "18", "52", "12", 0x23, false, true},
		{"fshr_i8_concat", "fshr", 8, "18", "52", "4", 0x23, false, true},
		{"fshr_i8_zero", "fshr", 8, "18", "52", "0", 0x34, false, true},
		{"fshl_i16", "fshl", 16, "4660", "22136", "4", 0x2345, false, true},
		{"fshr_i16", "fshr", 16, "4660", "22136", "4", 0x4567, false, true},
		{"fshl_i32_rot", "fshl", 32, "305419896", "305419896", "13", 0x8acf0246, false, true},
		{"fshr_i32_concat", "fshr", 32, "305419896", "2596069104", "8", 0x789abcde, false, true},
		{"fshl_i64_rot", "fshl", 64, "81985529216486895", "81985529216486895", "13", 0x68acf13579bde024, false, true},
		{"fshr_i64_mod", "fshr", 64, "81985529216486895", "18364758544493064720", "72", 0xeffedcba98765432, false, true},
		{"fshl_i32_unknown", "fshl", 32, "%input", "1", "5", 0, true, true},
		{"fshl_i1_unsupported", "fshl", 1, "1", "0", "0", 0, true, true},
		{"fshr_i1_unsupported", "fshr", 1, "1", "0", "0", 0, true, true},
		{"fshl_i64_ptr_operand", "fshl", 64, "%ptrint", "%ptrint", "13", 0, true, true},
		{"fshl_i64_ptr_shift", "fshl", 64, "1", "2", "%ptrint", 0, true, true},
		{"fshl_i128_global", "fshl", 128, "%wide", "%wide", "%wideshift", 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resultGlobal := fmt.Sprintf("@result = global i%d -1", tc.width)
			extraGlobals := ""
			setup := ""
			if tc.a == "%input" {
				setup = fmt.Sprintf("%%input = call i%d @unknown()", tc.width)
			}
			if tc.a == "%ptrint" || tc.c == "%ptrint" {
				extraGlobals = "@other = global i64 0\n"
				setup = "%ptrint = ptrtoint ptr @other to i64"
			}
			if tc.a == "%wide" {
				resultGlobal = "@result = global [16 x i8] zeroinitializer"
				extraGlobals = "@wideval = global [16 x i8] [i8 57, i8 48, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0]\n" +
					"@wideshift = global [16 x i8] [i8 13, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0, i8 0]\n"
				setup = "%wide = load i128, ptr @wideval\n\t%wideshift = load i128, ptr @wideshift"
			}
			irSrc := fmt.Sprintf(`
target datalayout = "e-m:e-i64:64-f80:128-n8:16:32:64-S128"
target triple = "x86_64--linux"
%[8]s
@folded = global i64 0
%[7]sdefine void @runtime.initAll() {
	call void @main.init(ptr undef)
	ret void
}
define internal void @main.init(ptr %%0) {
	%[2]s
	%%v = call i%[1]d @llvm.%[3]s.i%[1]d(i%[1]d %[4]s, i%[1]d %[5]s, i%[1]d %[6]s)
	store i%[1]d %%v, ptr @result
	store i64 42, ptr @folded
	ret void
}
declare i%[1]d @llvm.%[3]s.i%[1]d(i%[1]d, i%[1]d, i%[1]d)
declare i%[1]d @unknown()
`, tc.width, setup, tc.op, tc.a, tc.b, tc.c, extraGlobals, resultGlobal)

			ctx := llvm.NewContext()
			defer ctx.Dispose()
			path := filepath.Join(t.TempDir(), "fsh.ll")
			if err := os.WriteFile(path, []byte(irSrc), 0o600); err != nil {
				t.Fatal(err)
			}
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
			if err := Run(mod, time.Minute, DefaultMaxInterpBlockEntries, false); err != nil {
				t.Fatal(err)
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}

			fn := mod.NamedFunction("runtime.initAll")
			body := fn.String()
			if tc.expectFolded {
				if got := mod.NamedGlobal("folded").Initializer().ZExtValue(); got != 42 {
					t.Fatalf("folded = %d, want 42:\n%s", got, mod.String())
				}
			}
			if tc.runtime {
				if tc.expectFolded {
					if !strings.Contains(body, fmt.Sprintf("@llvm.%s.i%d(", tc.op, tc.width)) {
						t.Fatalf("expected %s at runtime:\n%s", tc.op, body)
					}
				} else if !strings.Contains(body, "@main.init(") {
					t.Fatalf("expected @main.init to remain at runtime:\n%s", body)
				}
				return
			}
			if got := mod.NamedGlobal("result").Initializer().ZExtValue(); got != tc.want {
				t.Fatalf("got %#x, want %#x:\n%s", got, tc.want, mod.String())
			}
			if inst := fn.EntryBasicBlock().FirstInstruction(); inst.IsAReturnInst().IsNil() {
				t.Fatalf("expected initializer to contain only a return:\n%s", body)
			}
		})
	}
}
