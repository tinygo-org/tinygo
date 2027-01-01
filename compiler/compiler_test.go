package compiler

import (
	"flag"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/internal/ir"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"github.com/tinygo-org/tinygo/loader"
	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

// Pass -update to go test to update the output of the test files.
var flagUpdate = flag.Bool("update", false, "update tests based on test output")

type testCase struct {
	file      string
	target    string
	scheduler string
}

func TestChannelLayouts(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}
	target, err := compileopts.LoadTarget(options)
	if err != nil {
		t.Fatal(err)
	}
	config := &compileopts.Config{Options: options, Target: target}
	program, err := loader.Load(config, "./testdata/channel.go", types.Config{
		Sizes: types.SizesFor("gc", "386"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := program.Parse(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"channelOp", "chanSelectState"} {
		runtimeType := program.Packages["runtime"].Pkg.Scope().Lookup(name).Type().Underlying().(*types.Struct)
		reflectType := program.Packages["internal/reflectlite"].Pkg.Scope().Lookup(name).Type().Underlying().(*types.Struct)
		if runtimeType.NumFields() != reflectType.NumFields() {
			t.Fatalf("%s field counts differ: runtime=%d, reflectlite=%d", name, runtimeType.NumFields(), reflectType.NumFields())
		}
		runtimeFields := make([]*types.Var, runtimeType.NumFields())
		reflectFields := make([]*types.Var, reflectType.NumFields())
		for i := range runtimeFields {
			runtimeFields[i] = runtimeType.Field(i)
			reflectFields[i] = reflectType.Field(i)
			if runtimeFields[i].Name() != reflectFields[i].Name() {
				t.Errorf("%s field %d names differ: runtime=%s, reflectlite=%s", name, i, runtimeFields[i].Name(), reflectFields[i].Name())
			}
		}
		for _, test := range []struct {
			arch  string
			sizes types.Sizes
		}{
			{"avr", &types.StdSizes{WordSize: 2, MaxAlign: 1}},
			{"386", types.SizesFor("gc", "386")},
			{"amd64", types.SizesFor("gc", "amd64")},
		} {
			t.Run(name+"/"+test.arch, func(t *testing.T) {
				sizes := test.sizes
				if sizes.Sizeof(runtimeType) != sizes.Sizeof(reflectType) || sizes.Alignof(runtimeType) != sizes.Alignof(reflectType) {
					t.Error("runtime and reflectlite struct sizes or alignments differ")
				}
				if !slices.Equal(sizes.Offsetsof(runtimeFields), sizes.Offsetsof(reflectFields)) {
					t.Error("runtime and reflectlite field offsets differ")
				}
				for i := range runtimeFields {
					if sizes.Sizeof(runtimeFields[i].Type()) != sizes.Sizeof(reflectFields[i].Type()) {
						t.Errorf("field %s sizes differ", runtimeFields[i].Name())
					}
				}
			})
		}
	}
}

func TestReflectGenericTypeName(t *testing.T) {
	const source = `package names
import "unsafe"
type Box[T any] struct{}
type Pair[A, B any] struct{}
type Token int
type Alias = Token
type Int = int
var byteBox Box[byte]
var runeBox Box[rune]
var anyBox Box[any]
var aliasBox Box[Alias]
var pointerBox Box[*Alias]
var arrayBox Box[[2]byte]
var mapBox Box[map[Alias][]rune]
var channelBox Box[chan (<-chan Alias)]
var sendBox Box[chan<- Alias]
var receiveBox Box[<-chan Alias]
var functionBox Box[func(value Alias, rest ...byte) (result []rune, err error)]
var emptyStructBox Box[struct{}]
var blankBox Box[struct { _ int }]
var structBox Box[struct { X byte; value Alias ` + "`json:\"value\"`" + ` }]
var embeddedBox Box[struct { Token }]
var embeddedPointerBox Box[struct { *Token }]
var embeddedAliasBox Box[struct { Int }]
var embeddedGenericBox Box[struct { Box[int] }]
var interfaceBox Box[interface { z(); Exported(value int) bool; a() }]
var unsafeBox Box[unsafe.Pointer]
var pairBox Pair[Alias, Box[byte]]
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "names.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	config := types.Config{Importer: importer.Default()}
	pkg, err := config.Check("example.com/names", fset, []*ast.File{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, want string
	}{
		{"byteBox", "Box[uint8]"},
		{"runeBox", "Box[int32]"},
		{"anyBox", "Box[interface {}]"},
		{"aliasBox", "Box[example.com/names.Token]"},
		{"pointerBox", "Box[*example.com/names.Token]"},
		{"arrayBox", "Box[[2]uint8]"},
		{"mapBox", "Box[map[example.com/names.Token][]int32]"},
		{"channelBox", "Box[chan (<-chan example.com/names.Token)]"},
		{"sendBox", "Box[chan<- example.com/names.Token]"},
		{"receiveBox", "Box[<-chan example.com/names.Token]"},
		{"functionBox", "Box[func(example.com/names.Token, ...uint8) ([]int32, error)]"},
		{"emptyStructBox", "Box[struct {}]"},
		{"blankBox", "Box[struct { example.com/names._ int }]"},
		{"structBox", `Box[struct { X uint8; example.com/names.value example.com/names.Token "json:\"value\"" }]`},
		{"embeddedBox", "Box[struct { example.com/names.Token }]"},
		{"embeddedPointerBox", "Box[struct { *example.com/names.Token }]"},
		{"embeddedAliasBox", "Box[struct { Int = int }]"},
		{"embeddedGenericBox", "Box[struct { Box = example.com/names.Box[int] }]"},
		{"interfaceBox", "Box[interface { Exported(int) bool; example.com/names.a(); example.com/names.z() }]"},
		{"unsafeBox", "Box[unsafe.Pointer]"},
		{"pairBox", "Pair[example.com/names.Token,example.com/names.Box[uint8]]"},
	} {
		t.Run(test.name, func(t *testing.T) {
			typ := pkg.Scope().Lookup(test.name).Type().(*types.Named)
			if got := reflectTypeName(typ); got != test.want {
				t.Errorf("name = %q, want %q", got, test.want)
			}
		})
	}
	box := pkg.Scope().Lookup("Box").Type()
	for _, path := range []string{"example.com/one", "example.com/two"} {
		fieldPkg := types.NewPackage(path, "same")
		field := types.NewVar(token.NoPos, fieldPkg, "value", types.Typ[types.Int])
		arg := types.NewStruct([]*types.Var{field}, nil)
		instance, err := types.Instantiate(nil, box, []types.Type{arg}, true)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := reflectTypeName(instance.(*types.Named)), "Box[struct { "+path+".value int }]"; got != want {
			t.Errorf("name = %q, want %q", got, want)
		}
	}
}

// Basic tests for the compiler. Build some Go files and compare the output with
// the expected LLVM IR for regression testing.
func TestCompiler(t *testing.T) {
	t.Parallel()

	// Determine Go minor version (e.g. 16 in go1.16.3).
	_, goMinor, err := goenv.GetGorootVersion()
	if err != nil {
		t.Fatal("could not read Go version:", err)
	}

	// Determine which tests to run, depending on the Go and LLVM versions.
	tests := []testCase{
		{"basic.go", "", ""},
		{"pointer.go", "", ""},
		{"slice.go", "", ""},
		{"rangeloop.go", "", ""},
		{"clearloop.go", "", ""},
		{"string.go", "", ""},
		{"float.go", "", ""},
		{"interface.go", "", ""},
		{"func.go", "", ""},
		{"defer.go", "cortex-m-qemu", ""},
		{"pragma.go", "", ""},
		{"goroutine.go", "wasm", "asyncify"},
		{"goroutine.go", "cortex-m-qemu", "tasks"},
		{"channel.go", "", ""},
		{"gc.go", "", ""},
		{"zeromap.go", "", ""},
		{"generics.go", "", ""},
		{"large.go", "", ""},
		{"memcmp.go", "", ""},
		{"go1.20.go", "", ""},
		{"go1.21.go", "", ""},
		{"lenrange.go", "", ""},
		{"lenrange.go", "arduino", ""},
		{"lenrange-wasmexport.go", "", ""},
		{"volatile.go", "", ""},
		{"arm.go", "cortex-m-qemu", ""},
		{"inlineasm.go", "cortex-m-qemu", ""},
		{"inlineasm-riscv.go", "riscv-qemu", ""},
		{"cabi.go", "maixbit", ""},
		{"cabi.go", "cortex-m-qemu", ""},
	}
	if goMinor >= 27 {
		tests = append(tests, testCase{"go1.27.go", "", ""})
	}

	for _, tc := range tests {
		name := tc.file
		targetString := "wasm"
		if tc.target != "" {
			targetString = tc.target
			name += "-" + tc.target
		}
		if tc.scheduler != "" {
			name += "-" + tc.scheduler
		}

		t.Run(name, func(t *testing.T) {
			options := &compileopts.Options{
				Target: targetString,
			}
			if tc.scheduler != "" {
				options.Scheduler = tc.scheduler
			}

			mod, errs := testCompilePackage(t, options, tc.file)
			if errs != nil {
				for _, err := range errs {
					t.Error(err)
				}
				return
			}

			err := llvm.VerifyModule(mod, llvm.PrintMessageAction)
			if err != nil {
				t.Error(err)
			}

			// Optimize IR a little.
			passOptions := llvm.NewPassBuilderOptions()
			defer passOptions.Dispose()
			err = mod.RunPasses("instcombine", llvm.TargetMachine{}, passOptions)
			if err != nil {
				t.Error(err)
			}

			outFilePrefix := tc.file[:len(tc.file)-3]
			if tc.target != "" {
				outFilePrefix += "-" + tc.target
			}
			if tc.scheduler != "" {
				outFilePrefix += "-" + tc.scheduler
			}
			outPath := "./testdata/" + outFilePrefix + ".ll"

			// Update test if needed. Do not check the result.
			if *flagUpdate {
				err := ir.WriteGolden(outPath, mod.String())
				if err != nil {
					t.Error("failed to write updated output file:", err)
				}
				return
			}

			expected, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatal("failed to read golden file:", err)
			}

			if diff := ir.Diff(string(expected), mod.String()); diff != "" {
				t.Errorf("output does not match expected output (re-run with -update to regenerate):\n%s", diff)
			}
		})
	}
}

func TestInlineAsmClobbers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		options     compileopts.Options
		constraints string
	}{
		{"arm", compileopts.Options{Target: "cortex-m-qemu"}, "~{memory},~{cpsr}"},
		{"arm64", compileopts.Options{GOOS: "linux", GOARCH: "arm64"}, "~{memory},~{nzcv}"},
		{"amd64", compileopts.Options{GOOS: "windows", GOARCH: "amd64"}, "~{memory},~{dirflag},~{fpsr},~{flags}"},
		{"386", compileopts.Options{GOOS: "linux", GOARCH: "386"}, "~{memory},~{dirflag},~{fpsr},~{flags}"},
		{"avr", compileopts.Options{Target: "arduino-uno"}, "~{memory},~{sreg}"},
		{"riscv", compileopts.Options{Target: "riscv-qemu"}, "~{memory}"},
		{"xtensa", compileopts.Options{Target: "adafruit-esp32-feather-v2"}, "~{memory}"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mod, errs := testCompilePackage(t, &tc.options, "inlineasm-clobbers.go")
			if len(errs) != 0 {
				t.Fatal(errs)
			}
			defer mod.Dispose()
			want := `asm sideeffect "nop", "` + tc.constraints + `"()`
			for _, name := range []string{"main.asm", "main.asmFull"} {
				got := mod.NamedFunction(name).String()
				if !strings.Contains(got, want) {
					t.Errorf("%s: expected %s in IR:\n%s", name, want, got)
				}
			}
		})
	}
}

func TestInlineAsmOperands(t *testing.T) {
	// Check the IR before LLVM optimization can remove the map.
	for _, debug := range []bool{false, true} {
		t.Run(strconv.FormatBool(debug), func(t *testing.T) {
			mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "cortex-m-qemu"}, "asmfull-operands.go", debug)
			if len(errs) != 0 {
				for _, err := range errs {
					t.Error(err)
				}
				return
			}
			defer mod.Dispose()
			if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
				t.Fatal(err)
			}
			asm := mod.NamedFunction("main.inlineAsm").String()
			if strings.Contains(asm, "hashmap") || strings.Contains(asm, "interface") {
				t.Errorf("inline asm operands created a map or interface:\n%s", asm)
			}
			operand := strings.Index(asm, "main.operand")
			call := strings.Index(asm, "asm sideeffect")
			if operand < 0 || call < operand || !strings.Contains(asm, "mov $0, ${1}") {
				t.Errorf("missing operand evaluation or inline asm:\n%s", asm)
			}
			ordered := mod.NamedFunction("main.inlineAsmOrdered").String()
			first := strings.Index(ordered, "call i32 @main.firstOperand")
			second := strings.Index(ordered, "call i32 @main.secondOperand")
			inline := strings.Index(ordered, "asm sideeffect")
			if first < 0 || second <= first || inline <= second || !strings.Contains(ordered, "add $0, ${1}, ${2}") {
				t.Errorf("operands were not evaluated in order before inline asm:\n%s", ordered)
			}
			if strings.Contains(ordered, "hashmap") || strings.Contains(ordered, "interface") {
				t.Errorf("inline asm operands created a map or interface:\n%s", ordered)
			}
			for _, name := range []string{"ordinaryMap", "sharedMap"} {
				ir := mod.NamedFunction("main." + name).String()
				if !strings.Contains(ir, "hashmap") {
					t.Errorf("%s lost its map operations:\n%s", name, ir)
				}
			}
		})
	}
}

func TestWasmExportBasicBlockContext(t *testing.T) {
	for _, scheduler := range []string{"none", "asyncify"} {
		t.Run(scheduler, func(t *testing.T) {
			mod, errs := testCompilePackage(t, &compileopts.Options{
				Target:    "wasm",
				Scheduler: scheduler,
			}, "lenrange-wasmexport.go")
			if len(errs) != 0 {
				t.Fatal(errs)
			}
			defer mod.Dispose()

			fn := mod.NamedFunction("main.exportString#wasmexport")
			if fn.IsNil() {
				t.Fatal("wasm export wrapper not found")
			}
			if got := fn.EntryBasicBlock().AsValue().Type().Context(); got != mod.Context() {
				t.Fatalf("wasm export entry block context = %v, want %v", got, mod.Context())
			}
		})
	}
}

func TestCGoGlobalOrder(t *testing.T) {
	for range 10 {
		mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "cgo-global-order.go")
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		var names []string
		for global := mod.FirstGlobal(); !global.IsNil(); global = llvm.NextGlobal(global) {
			if strings.HasSuffix(global.Name(), "$funcaddr") {
				names = append(names, global.Name())
			}
		}
		mod.Dispose()
		if len(names) != 4 || !slices.IsSorted(names) {
			t.Fatalf("CGo globals are not in name order: %v", names)
		}
	}
}

func TestCGoPragmas(t *testing.T) {
	mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "cgo-pragmas.go")
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	defer mod.Dispose()

	fn := mod.NamedFunction("variadicNoescape")
	if fn.IsNil() {
		t.Fatal("missing variadicNoescape declaration")
	}
	if !fn.GlobalValueType().IsFunctionVarArg() {
		t.Error("C function declaration is not variadic")
	}
	nocapture := fn.GetEnumAttributeAtIndex(1, llvm.AttributeKindID(llvmutil.NoCaptureAttrName()))
	if !llvmutil.IsNoCapture(nocapture) {
		t.Error("C function pointer parameter can escape")
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
}

func TestPragmaSourceBodies(t *testing.T) {
	t.Run("definitions", func(t *testing.T) {
		mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "pragma-dependencies.go")
		defer mod.Dispose()
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		for _, name := range []string{
			"github.com/tinygo-org/tinygo/compiler/testdata/pragmadeps.Definition",
			"(*github.com/tinygo-org/tinygo/compiler/testdata/pragmadeps.Register).Get",
			"github.com/tinygo-org/tinygo/compiler/testdata/pragmadeps.Section",
			"github.com/tinygo-org/tinygo/compiler/testdata/pragmadeps.Interrupt",
			"github.com/tinygo-org/tinygo/compiler/testdata/pragmadeps.WasmExport",
		} {
			fn := mod.NamedFunction(name)
			if fn.IsNil() {
				t.Fatalf("missing dependency function %s", name)
			}
			if fn.BasicBlocksCount() != 0 {
				t.Errorf("dependency function %s was built", name)
			}
		}
		if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("placements", func(t *testing.T) {
		data, err := os.ReadFile("testdata/pragmadeps/pragma.go")
		if err != nil {
			t.Fatal(err)
		}
		var expected []string
		for line := range strings.SplitSeq(string(data), "\n") {
			if after, ok := strings.CutPrefix(line, "// ERROR: "); ok {
				expected = append(expected, after)
			}
		}

		mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "pragma-dependency-errors.go")
		defer mod.Dispose()
		var actual []string
		for _, err := range errs {
			actual = append(actual, err.(types.Error).Msg)
		}
		slices.Sort(expected)
		slices.Sort(actual)
		if !slices.Equal(expected, actual) {
			t.Errorf("expected errors %q, got %q", expected, actual)
		}
	})
}

func TestOptimizedLargeAggregateABI(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}
	mod, errs := testCompilePackage(t, options, "large-optimized.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	passOptions := llvm.NewPassBuilderOptions()
	defer passOptions.Dispose()
	if err := mod.RunPasses("default<O2>", llvm.TargetMachine{}, passOptions); err != nil {
		t.Fatal(err)
	}

	resultFn := mod.NamedFunction("main.makeLargeOptimizedValue")
	if resultFn.IsNil() {
		t.Fatal("missing function main.makeLargeOptimizedValue")
	}
	if resultType := resultFn.GlobalValueType().ReturnType(); resultType.TypeKind() != llvm.VoidTypeKind {
		t.Errorf("large aggregate result was promoted to %s", resultType)
	}

	for _, name := range []string{
		"main.makeLargeOptimizedValue",
		"main.readLargeOptimizedValue",
		"main.readMixedLargeOptimizedValue",
	} {
		fn := mod.NamedFunction(name)
		if fn.IsNil() {
			t.Fatalf("missing function %s", name)
		}
		if paramType := fn.GlobalValueType().ParamTypes()[0]; paramType.TypeKind() != llvm.PointerTypeKind {
			t.Errorf("%s aggregate parameter was promoted to %s", name, paramType)
		}
	}
}

func TestLargeAggregateZeroStore(t *testing.T) {
	mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "aggregate-storage.go")
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main.resetStorage", "main.resetArray"} {
		ir := mod.NamedFunction(name).String()
		if strings.Contains(ir, "store %main.storageValue") || strings.Contains(ir, "store [4096 x i8]") {
			t.Errorf("%s stores a full zero aggregate", name)
		}
		if !strings.Contains(ir, "@llvm.memset.") {
			t.Errorf("%s does not zero storage with memset", name)
		}
	}
	if ir := mod.NamedFunction("main.resetStorage").String(); !strings.Contains(ir, "i32 4100, i1 false") {
		t.Error("struct reset does not zero the full storage")
	}
	if ir := mod.NamedFunction("main.resetArray").String(); !strings.Contains(ir, "i32 4096, i1 false") {
		t.Error("array reset does not zero the full storage")
	}
	if ir := mod.NamedFunction("main.resetSmallArray").String(); !strings.Contains(ir, "store [4 x i8] zeroinitializer") {
		t.Error("small zero aggregate no longer uses a direct store")
	}
}

func TestLargeAggregateDebugValue(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm"}, "aggregate-storage.go", true)
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	ir := mod.NamedFunction("main.copyStorage").String()
	if strings.Contains(ir, "load %main.storageValue") {
		t.Error("debug value loads the full aggregate")
	}
	if !strings.Contains(ir, "!DIExpression(DW_OP_deref)") {
		t.Error("indirect debug value has no dereference expression")
	}
	if !strings.Contains(ir, "@llvm.memcpy.") {
		t.Error("aggregate value does not preserve its copy")
	}
	for line := range strings.Lines(mod.NamedFunction("main.compareArray").String()) {
		if strings.Contains(line, "#dbg_value(ptr %src,") && strings.Contains(line, "DW_OP_deref") {
			t.Errorf("debug value reads through the source pointer, which changes later: %s", strings.TrimSpace(line))
		}
	}
}

func TestLargeAggregateCompare(t *testing.T) {
	mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "aggregate-storage.go")
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main.compareStorage", "main.compareZeroStorage", "main.compareStorageWithBlank", "main.compareNonBinaryArray", "main.compareZeroNonBinaryArray", "main.compareBlankOversized"} {
		ir := mod.NamedFunction(name).String()
		if strings.Contains(ir, "load %main.storageValue") || strings.Contains(ir, "load %main.storageWithBlank") || strings.Contains(ir, "load %main.blankOversized") || strings.Contains(ir, "load [4096 x i8]") || strings.Contains(ir, "load [1025 x double]") {
			t.Errorf("%s loads a full aggregate:\n%s", name, ir)
		}
		if strings.Contains(ir, "@runtime.alloc(") {
			t.Errorf("%s allocates memory for comparison:\n%s", name, ir)
		}
	}
	if ir := mod.NamedFunction("main.compareStorage").String(); !strings.Contains(ir, "@runtime.memCompareBytes(") {
		t.Errorf("compareStorage does not use memCompareBytes:\n%s", ir)
	}
	if ir := mod.NamedFunction("main.compareZeroStorage").String(); !strings.Contains(ir, "@runtime.memIsZeroBytes(") {
		t.Errorf("compareZeroStorage does not use memIsZeroBytes:\n%s", ir)
	}
	if ir := mod.NamedFunction("main.compareStorageWithBlank").String(); strings.Contains(ir, "i32 16,") {
		t.Errorf("compareStorageWithBlank compares the blank field:\n%s", ir)
	}
	if ir := mod.NamedFunction("main.compareNonBinaryArray").String(); !strings.Contains(ir, "@_tinygo_array_cmp_f64(") {
		t.Errorf("compareNonBinaryArray does not use _tinygo_array_cmp_f64:\n%s", ir)
	}
	if ir := mod.NamedFunction("main.compareZeroNonBinaryArray").String(); !strings.Contains(ir, "@_tinygo_array_iszero_f64(") {
		t.Errorf("compareZeroNonBinaryArray does not use _tinygo_array_iszero_f64:\n%s", ir)
	}
}

func TestLargeSliceElement(t *testing.T) {
	options := &compileopts.Options{GOOS: "linux", GOARCH: "amd64"}
	mod, errs := testCompilePackage(t, options, "slice-large-element.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	fn := mod.NamedFunction("main.makeLargeElementSlice")
	if fn.IsNil() {
		t.Fatal("missing function main.makeLargeElementSlice")
	}
	if ir := fn.String(); !strings.Contains(ir, "icmp ugt i64 %len, 8388608") {
		t.Errorf("large element slice does not use the 48-bit allocation limit:\n%s", ir)
	}
}

func TestLargeSliceElement32Bit(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}
	mod, errs := testCompilePackage(t, options, "slice-large-element.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	mod.Dispose()
}

func TestLargeChanElement(t *testing.T) {
	tests := []struct {
		name    string
		options *compileopts.Options
		limits  map[string]uint64
	}{
		{"linux/amd64", &compileopts.Options{GOOS: "linux", GOARCH: "amd64"}, map[string]uint64{
			"main.makeLargeElementChan": 1 << 48 / (32 << 20),
			"main.makeEmptyStructChan":  1<<63 - 1,
		}},
		{"wasm", &compileopts.Options{Target: "wasm"}, map[string]uint64{
			"main.makeLargeElementChan": (1<<31 - 1) / (32 << 20),
			"main.makeEmptyStructChan":  1<<31 - 1,
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mod, errs := testCompilePackage(t, tc.options, "channel-large-element.go")
			if len(errs) != 0 {
				for _, err := range errs {
					t.Error(err)
				}
				return
			}
			defer mod.Dispose()

			for name, want := range tc.limits {
				fn := mod.NamedFunction(name)
				if fn.IsNil() {
					t.Fatalf("missing function %s", name)
				}
				got, ok := chanBufferLimit(fn)
				if !ok {
					t.Errorf("%s: no buffer size check:\n%s", name, fn.String())
				} else if got != want {
					t.Errorf("%s: buffer size limit is %d, want %d", name, got, want)
				}
			}
		})
	}
}

// chanBufferLimit returns the constant operand of the icmp ugt instruction
// of the channel buffer size check in fn.
func chanBufferLimit(fn llvm.Value) (uint64, bool) {
	for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
		for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if inst.IsAICmpInst().IsNil() || inst.IntPredicate() != llvm.IntUGT {
				continue
			}
			if limit := inst.Operand(1); !limit.IsAConstantInt().IsNil() {
				return limit.ZExtValue(), true
			}
		}
	}
	return 0, false
}

func TestNonBlockingSelectLargeSend(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}
	mod, errs := testCompilePackage(t, options, "channel-nonblocking-large.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	function := mod.NamedFunction("main.selectNonBlockingLargeSend")
	if function.IsNil() {
		t.Fatal("missing function main.selectNonBlockingLargeSend")
	}
	ir := function.String()
	if strings.Contains(ir, "load %main.largeChannelValue") {
		t.Error("non-blocking select send loads the large channel value")
	}
	if strings.Contains(ir, "store %main.largeChannelValue") {
		t.Error("non-blocking select send copies the large channel value")
	}
	if !strings.Contains(ir, "@runtime.chanTrySend") {
		t.Error("non-blocking select send does not call runtime.chanTrySend")
	}
}

func TestAggregateFunctionABI(t *testing.T) {
	for _, target := range []string{"wasm", "cortex-m-qemu"} {
		t.Run(target, func(t *testing.T) {
			options := &compileopts.Options{Target: target}
			if target != "wasm" {
				options.Scheduler = "tasks"
			}
			mod, errs := testCompilePackage(t, options, "aggregate-abi.go")
			if len(errs) != 0 {
				for _, err := range errs {
					t.Error(err)
				}
				return
			}
			defer mod.Dispose()

			passOptions := llvm.NewPassBuilderOptions()
			defer passOptions.Dispose()
			if err := mod.RunPasses("default<O2>", llvm.TargetMachine{}, passOptions); err != nil {
				t.Fatal(err)
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}

			checkFunctionParamABI(t, mod, "main.readDirectAggregates", false, false)
			checkFunctionParamABI(t, mod, "main.readLimitAggregates", false, false)
			checkFunctionParamABI(t, mod, "main.readBoundaryAggregates", true, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false)
			checkFunctionParamABI(t, mod, "main.readAggregates", true, true)
			checkFunctionParamABI(t, mod, "main.readSingleAggregate", true)
			checkFunctionParamABI(t, mod, "main.readThreeAggregates", true, true, true)
			checkFunctionParamABI(t, mod, "main.readResultBudget", false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, true)
			checkFunctionParamABI(t, mod, "readAggregateExport", false)
			if target == "wasm" {
				if err := ValidateWasmFunctionParameters(mod); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func checkFunctionParamABI(t *testing.T, mod llvm.Module, name string, indirect ...bool) {
	t.Helper()
	fn := mod.NamedFunction(name)
	if fn.IsNil() {
		t.Fatalf("missing function %s", name)
	}
	paramTypes := fn.GlobalValueType().ParamTypes()
	for i, wantIndirect := range indirect {
		gotIndirect := paramTypes[i].TypeKind() == llvm.PointerTypeKind
		if gotIndirect != wantIndirect {
			t.Errorf("%s parameter %d indirect=%t, want %t", name, i, gotIndirect, wantIndirect)
		}
	}
}

func TestAggregateExportedInterfaceABI(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run("debug="+strconv.FormatBool(debug), func(t *testing.T) {
			options := &compileopts.Options{Target: "wasm"}
			mod, errs := testCompilePackageWithDebug(t, options, "aggregate-export-abi.go", debug)
			defer mod.Dispose()

			for _, err := range errs {
				t.Error(err)
			}
			if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
				t.Fatal(err)
			}

			var markedWrappers int
			for fn := mod.FirstFunction(); !fn.IsNil(); fn = llvm.NextFunction(fn) {
				if attr := fn.GetStringAttributeAtIndex(-1, "tinygo-interface-abi-error"); !attr.IsNil() {
					markedWrappers++
				}
			}
			if markedWrappers != 2 {
				t.Errorf("found %d exported interface ABI markers, want 2", markedWrappers)
			}
			if mod.NamedFunction("exportedPointerReceiverCall$invoke").IsNil() {
				t.Error("exported method with a pointer receiver has no wrapper")
			}
			if err := ValidateWasmFunctionParameters(mod); err == nil {
				t.Error("missing oversized WebAssembly signature error")
			} else if !strings.Contains(err.Error(), "exported functions cannot lower aggregate parameters indirectly") {
				t.Errorf("unexpected oversized WebAssembly signature error: %v", err)
			}

			target, err := compileopts.LoadTarget(options)
			if err != nil {
				t.Fatal(err)
			}
			err = transform.LowerInterfaces(mod, &compileopts.Config{
				Options: options,
				Target:  target,
			})
			if err == nil {
				t.Fatal("missing exported interface ABI error")
			}
			errList, ok := err.(scanner.ErrorList)
			if !ok {
				t.Fatalf("expected scanner.ErrorList, got %T", err)
			}
			if len(errList) != 2 {
				t.Fatalf("got %d exported interface ABI errors, want 2", len(errList))
			}
			if debug {
				for _, err := range errList {
					if !strings.HasSuffix(err.Pos.Filename, "aggregate-export-abi.go") || err.Pos.Line == 0 {
						t.Errorf("missing source position in exported interface ABI error: %v", err)
					}
				}
			}
		})
	}
}

func TestWrapperDebugInfo(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm"}, "wrapper-debug.go", true)
	defer mod.Dispose()
	for _, err := range errs {
		t.Error(err)
	}

	for _, test := range []struct {
		name string
		line uint
	}{
		{"(main.wrapperValue).get$bound", 5},
		{"(main.getter).get$thunk", 9},
		{"(*main.wrapperValue).get", 5},
	} {
		name := test.name
		fn := mod.NamedFunction(name)
		if fn.IsNil() {
			t.Errorf("missing function %s", name)
			continue
		}
		sp := fn.Subprogram()
		if sp.IsNil() {
			t.Errorf("%s has no subprogram", name)
			continue
		}
		if line := sp.SubprogramLine(); line != test.line {
			t.Errorf("%s subprogram line is %d, want %d", name, line, test.line)
		}
		if file := sp.ScopeFile().FileFilename(); !strings.HasSuffix(file, "wrapper-debug.go") {
			t.Errorf("%s subprogram file is %q", name, file)
		}
		for bb := fn.FirstBasicBlock(); !bb.IsNil(); bb = llvm.NextBasicBlock(bb) {
			for inst := bb.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
				if !inst.IsACallInst().IsNil() && inst.InstructionDebugLoc().IsNil() {
					t.Errorf("%s has a call without a debug location", name)
				}
			}
		}
	}
}

func TestValidateWasmFunctionParameters(t *testing.T) {
	for _, test := range []struct {
		name         string
		params       int
		resultFields int
		declaration  bool
		used         bool
		wantError    bool
	}{
		{"at limit", 999, 2, false, false, false},
		{"hidden result over limit", 1000, 2, false, false, true},
		{"single result at limit", 1000, 1, false, false, false},
		{"empty result at limit", 1000, 0, false, false, false},
		{"unused declaration", 1001, 0, true, false, false},
		{"used declaration", 1001, 0, true, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := ctx.NewModule("test")
			defer mod.Dispose()
			builder := mod.NewBuilder()
			defer builder.Dispose()

			paramTypes := make([]llvm.Type, test.params)
			for i := range paramTypes {
				paramTypes[i] = ctx.Int32Type()
			}
			resultFields := make([]llvm.Type, test.resultFields)
			for i := range resultFields {
				resultFields[i] = ctx.Int32Type()
			}
			resultType := ctx.StructType(resultFields, false)
			fnType := llvm.FunctionType(resultType, paramTypes, false)
			fn := llvm.AddFunction(mod, "test", fnType)
			if test.declaration {
				if test.used {
					caller := llvm.AddFunction(mod, "caller", llvm.FunctionType(ctx.VoidType(), nil, false))
					block := ctx.AddBasicBlock(caller, "entry")
					builder.SetInsertPointAtEnd(block)
					args := make([]llvm.Value, len(paramTypes))
					for i, paramType := range paramTypes {
						args[i] = llvm.Undef(paramType)
					}
					builder.CreateCall(fnType, fn, args, "")
					builder.CreateRetVoid()
				}
			} else {
				block := ctx.AddBasicBlock(fn, "entry")
				builder.SetInsertPointAtEnd(block)
				builder.CreateRet(llvm.Undef(resultType))
			}

			err := ValidateWasmFunctionParameters(mod)
			if (err != nil) != test.wantError {
				t.Errorf("ValidateWasmFunctionParameters() error = %v, wantError = %t", err, test.wantError)
			}
		})
	}
}

func TestDarwinCgoImportDynamic(t *testing.T) {
	t.Parallel()

	options := &compileopts.Options{GOOS: "darwin", GOARCH: "arm64"}
	mod, errs := testCompilePackage(t, options, "cgo-import-dynamic.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	ir := mod.String()
	if !strings.Contains(ir, `declare void @"remote$INODE64"()`) {
		t.Error("missing external declaration for cgo_import_dynamic remote symbol")
	}
	if !strings.Contains(ir, `ptrtoint (ptr @"remote$INODE64" to i64)`) {
		t.Error("trampoline address load was not replaced with the remote symbol address")
	}
	if strings.Contains(ir, "load i64, ptr @main.libc_test_trampoline_addr") {
		t.Error("trampoline address global was loaded instead of using the remote symbol address")
	}
	if !strings.Contains(ir, "ptrtoint (ptr @syscall_libc_ioctl to i64)") {
		t.Error("variadic ioctl import was not routed through its fixed-signature wrapper")
	}
	for _, remote := range []string{"open", "openat", "fcntl"} {
		if !strings.Contains(ir, "ptrtoint (ptr @syscall_libc_"+remote+" to i64)") {
			t.Errorf("variadic %s import was not routed through its fixed-signature wrapper", remote)
		}
		if strings.Contains(ir, "declare void @"+remote+"()") {
			t.Errorf("variadic %s import was declared directly instead of using its wrapper", remote)
		}
	}
	if !strings.Contains(ir, "ptrtoint (ptr @remote_nolib to i64)") {
		t.Error("cgo_import_dynamic without a library operand was not honored")
	}
	if !strings.Contains(ir, "ptrtoint (ptr @libc_self to i64)") {
		t.Error("cgo_import_dynamic without a remote symbol did not default to the local symbol")
	}
	if !strings.Contains(ir, "load i32, ptr @main.libc_badtype_trampoline_addr") {
		t.Error("load of a non-uintptr trampoline global was replaced instead of being left alone")
	}
	if strings.Contains(ir, "@bad_remote") {
		t.Error("a declaration was created for the remote symbol of a non-uintptr trampoline global")
	}
}

// TestDarwinCgoImportDynamicErrors checks the compile errors for misplaced
// directives and for a remote symbol that collides with a global variable.
func TestDarwinCgoImportDynamicErrors(t *testing.T) {
	t.Parallel()

	// Read the expected errors from the test file.
	var expected []string
	data, err := os.ReadFile("testdata/cgo-import-dynamic-errors.go")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if after, ok := strings.CutPrefix(line, "// ERROR: "); ok {
			expected = append(expected, after)
		}
	}

	options := &compileopts.Options{GOOS: "darwin", GOARCH: "arm64"}
	mod, errs := testCompilePackage(t, options, "cgo-import-dynamic-errors.go")
	defer mod.Dispose()

	var actual []string
	for _, err := range errs {
		actual = append(actual, err.(types.Error).Msg)
	}
	slices.Sort(expected)
	slices.Sort(actual)
	if !slices.Equal(expected, actual) {
		t.Errorf("expected errors %q, got %q", expected, actual)
	}
}

func TestAutomaticInlining(t *testing.T) {
	alwaysInlineKind := llvm.AttributeKindID("alwaysinline")
	noInlineKind := llvm.AttributeKindID("noinline")
	for _, opt := range []struct {
		level   string
		enabled bool
	}{
		{level: "0"},
		{level: "1"},
		{level: "2", enabled: true},
		{level: "s", enabled: true},
		{level: "z", enabled: true},
	} {
		t.Run(opt.level, func(t *testing.T) {
			options := &compileopts.Options{
				Target: "wasm",
				Opt:    opt.level,
			}
			mod, errs := testCompilePackage(t, options, "inline-heuristic.go")
			if len(errs) != 0 {
				for _, err := range errs {
					t.Error(err)
				}
				return
			}
			defer mod.Dispose()

			for _, test := range []struct {
				name     string
				noInline bool
			}{
				{name: "main.inlineFastPath"},
				{name: "main.inlineSingleCall"},
				{name: "main.inlineConstructor"},
				{name: "main.inlineConstructorWrapper"},
				{name: "main.inlineConstructorChecked"},
				{name: "main.inlineConstructorExpensive"},
				{name: "main.inlineNonAllocatingPointer"},
				{name: "main.inlineComplexSlowPath"},
				{name: "main.inlineExpensiveSlowPath"},
				{name: "main.inlineTooExpensive"},
				{name: "main.inlineRecursive"},
				{name: "main.inlineMutualA"},
				{name: "main.inlineMutualB"},
				{name: "main.inlineWithDefer"},
				{name: "main.inlineWithGo"},
				{name: "main.inlineWithRecover", noInline: true},
				{name: "main.inlineDisabled", noInline: true},
			} {
				fn := mod.NamedFunction(test.name)
				if fn.IsNil() {
					t.Fatalf("missing function %s", test.name)
				}
				if got := !fn.GetEnumFunctionAttribute(alwaysInlineKind).IsNil(); got {
					t.Errorf("%s has function-wide alwaysinline", test.name)
				}
				if got := !fn.GetEnumFunctionAttribute(noInlineKind).IsNil(); got != test.noInline {
					t.Errorf("%s noinline: got %v, want %v", test.name, got, test.noInline)
				}
			}

			mainFn := mod.NamedFunction("main.main")
			if mainFn.IsNil() {
				t.Fatal("missing function main.main")
			}
			for fn := range llvmutil.Functions(mod) {
				for block := range llvmutil.BasicBlocks(fn) {
					for instruction := range llvmutil.Instructions(block) {
						if instruction.IsACallInst().IsNil() {
							continue
						}
						callee := instruction.CalledValue()
						if callee.IsAFunction().IsNil() || callee.GetEnumFunctionAttribute(noInlineKind).IsNil() {
							continue
						}
						if !instruction.GetCallSiteEnumAttribute(-1, alwaysInlineKind).IsNil() {
							t.Errorf("%s forces inlining of noinline function %s", fn.Name(), callee.Name())
						}
					}
				}
			}
			callSites := make(map[string][]bool)
			for block := range llvmutil.BasicBlocks(mainFn) {
				for instruction := range llvmutil.Instructions(block) {
					if instruction.IsACallInst().IsNil() {
						continue
					}
					callee := instruction.CalledValue()
					if callee.IsAFunction().IsNil() {
						continue
					}
					name := callee.Name()
					callSites[name] = append(callSites[name],
						!instruction.GetCallSiteEnumAttribute(-1, alwaysInlineKind).IsNil())
				}
			}
			for _, test := range []struct {
				name string
				want []bool
			}{
				{name: "main.inlineFastPath", want: []bool{opt.enabled, opt.enabled}},
				{name: "main.inlineFastPathHint", want: []bool{opt.enabled}},
				{name: "main.inlineFastPathGeneric[basic:int]", want: []bool{opt.enabled}},
				{name: "main.inlineSingleCall", want: []bool{false}},
				{name: "main.inlineConstructor", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorWrapper", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorMulti", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorMultiWrapper", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorErrOnly", want: []bool{false}},
				{name: "main.inlineConstructorGeneric[basic:int]", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorHint", want: []bool{opt.enabled}},
				{name: "main.inlineSliceConstructor", want: []bool{opt.enabled}},
				{name: "main.inlineInterfaceConstructor", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorChecked", want: []bool{opt.enabled}},
				{name: "main.inlineConstructorExpensive", want: []bool{false}},
				{name: "main.inlineNonAllocatingPointer", want: []bool{false}},
				{name: "main.inlineComplexSlowPath", want: []bool{false}},
				{name: "main.inlineTooExpensive", want: []bool{false}},
				{name: "main.inlineRecursive", want: []bool{false}},
				{name: "main.inlineMutualA", want: []bool{false}},
				{name: "main.inlineWithDefer", want: []bool{false}},
				{name: "main.inlineWithGo", want: []bool{false}},
				{name: "main.inlineWithRecover", want: []bool{false}},
				{name: "main.inlineDisabled", want: []bool{false}},
			} {
				if got := callSites[test.name]; !slices.Equal(got, test.want) {
					t.Errorf("%s call-site attributes: got %v, want %v", test.name, got, test.want)
				}
			}
		})
	}
}

func TestCompilerErrors(t *testing.T) {
	t.Parallel()

	// Read expected errors from the test file.
	var expectedErrors []string
	errorsFile, err := os.ReadFile("testdata/errors.go")
	if err != nil {
		t.Error(err)
	}
	for line := range strings.SplitSeq(string(errorsFile), "\n") {
		if after, ok := strings.CutPrefix(line, "// ERROR: "); ok {
			expectedErrors = append(expectedErrors, after)
		}
	}

	// Compile the Go file with errors.
	options := &compileopts.Options{
		Target: "wasm",
	}
	_, errs := testCompilePackage(t, options, "errors.go")

	// Check whether the actual errors match the expected errors.
	expectedErrorsIdx := 0
	for _, err := range errs {
		err := err.(types.Error)
		position := err.Fset.Position(err.Pos)
		position.Filename = "errors.go" // don't use a full path
		if expectedErrorsIdx >= len(expectedErrors) || expectedErrors[expectedErrorsIdx] != err.Msg {
			t.Errorf("unexpected compiler error: %s: %s", position.String(), err.Msg)
			continue
		}
		expectedErrorsIdx++
	}
}

func TestAggregateValueCount(t *testing.T) {
	t.Parallel()

	ctx := llvm.NewContext()
	defer ctx.Dispose()

	byteType := ctx.Int8Type()
	tests := []struct {
		name     string
		typ      llvm.Type
		count    uint64
		exceeded bool
	}{
		{"empty", llvm.ArrayType(byteType, 0), 0, false},
		{"limit", llvm.ArrayType(byteType, maxDirectAggregateValues), maxDirectAggregateValues, false},
		{"over limit", llvm.ArrayType(byteType, maxDirectAggregateValues+1), 0, true},
		{"combined limit", ctx.StructType([]llvm.Type{
			llvm.ArrayType(byteType, maxDirectAggregateValues/2),
			llvm.ArrayType(byteType, maxDirectAggregateValues/2),
		}, false), maxDirectAggregateValues, false},
		{"combined over limit", ctx.StructType([]llvm.Type{
			llvm.ArrayType(byteType, maxDirectAggregateValues-1),
			llvm.ArrayType(byteType, maxDirectAggregateValues-1),
		}, false), 0, true},
		{"comma-ok over limit", ctx.StructType([]llvm.Type{
			llvm.ArrayType(byteType, maxDirectAggregateValues),
			ctx.Int1Type(),
		}, false), 0, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			count, exceeded := aggregateValueCountLimit(test.typ, 0, maxDirectAggregateValues)
			if exceeded != test.exceeded {
				t.Errorf("expected exceeded=%t, got %t", test.exceeded, exceeded)
			}
			if !exceeded && count != test.count {
				t.Errorf("expected count=%d, got %d", test.count, count)
			}
		})
	}
}

// Build a package given a number of compiler options and a file.
func testCompilePackage(t *testing.T, options *compileopts.Options, file string) (llvm.Module, []error) {
	return testCompilePackageWithDebug(t, options, file, false)
}

func testCompilePackageWithDebug(t *testing.T, options *compileopts.Options, file string, debug bool) (llvm.Module, []error) {
	return testCompileImportedPackage(t, options, file, "", debug)
}

// testCompileImportedPackage compiles the package importPath that file
// imports, or the main package if importPath is empty.
func testCompileImportedPackage(t *testing.T, options *compileopts.Options, file, importPath string, debug bool) (llvm.Module, []error) {
	target, err := compileopts.LoadTarget(options)
	if err != nil {
		t.Fatal("failed to load target:", err)
	}
	config := &compileopts.Config{
		Options: options,
		Target:  target,
	}
	var speedLevel, sizeLevel int
	if options.Opt != "" {
		_, speedLevel, sizeLevel = config.OptLevel()
	}
	compilerConfig := &Config{
		Triple:             config.Triple(),
		Features:           config.Features(),
		ABI:                config.ABI(),
		GOOS:               config.GOOS(),
		GOARCH:             config.GOARCH(),
		CodeModel:          config.CodeModel(),
		RelocationModel:    config.RelocationModel(),
		SpeedLevel:         speedLevel,
		SizeLevel:          sizeLevel,
		Scheduler:          config.Scheduler(),
		AutomaticStackSize: config.AutomaticStackSize(),
		DefaultStackSize:   config.StackSize(),
		NeedsStackObjects:  config.NeedsStackObjects(),
		PanicUnwind:        config.PanicUnwind(),
		Debug:              debug,
		Optimized:          options.Opt != "" && config.Optimized(),
	}
	machine, err := NewTargetMachine(compilerConfig)
	if err != nil {
		t.Fatal("failed to create target machine:", err)
	}
	defer machine.Dispose()

	// Load entire program AST into memory.
	lprogram, err := loader.Load(config, "./testdata/"+file, types.Config{
		Sizes: Sizes(machine),
	})
	if err != nil {
		t.Fatal("failed to create target machine:", err)
	}
	err = lprogram.Parse()
	if err != nil {
		t.Fatalf("could not parse test case %s: %s", file, err)
	}

	// Compile AST to IR.
	program := lprogram.LoadSSA()
	pkg := lprogram.MainPkg()
	moduleName := file
	if importPath != "" {
		pkg = lprogram.Packages[importPath]
		if pkg == nil {
			t.Fatalf("%s does not import %s", file, importPath)
		}
		moduleName = importPath
	}
	ssaPkg := program.Package(pkg.Pkg)
	ssaPkg.Build()
	return CompilePackage(moduleName, pkg, ssaPkg, machine, compilerConfig, false)
}

// The bodies of arm.SEV, arm.WFE and arm.WFI are used by function values.
func TestARMEventFunctions(t *testing.T) {
	t.Parallel()

	options := &compileopts.Options{Target: "cortex-m-qemu"}
	mod, errs := testCompileImportedPackage(t, options, "arm.go", "device/arm", false)
	defer mod.Dispose()
	for _, err := range errs {
		t.Error(err)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	for name, insn := range armEventInstructions {
		fn := mod.NamedFunction(name)
		if fn.IsNil() || fn.IsDeclaration() {
			t.Errorf("%s: no function body", name)
			continue
		}
		want := `call void asm sideeffect "` + insn + `", "~{memory}"()`
		if ir := fn.String(); !strings.Contains(ir, want) {
			t.Errorf("%s: body does not contain %s:\n%s", name, want, ir)
		}
	}
}

// LLVM removes the readback checks unless the accesses are volatile.
func TestPSRAMReadback(t *testing.T) {
	t.Parallel()

	options := &compileopts.Options{Target: "rp2350b-mini-a"}
	mod, errs := testCompileImportedPackage(t, options, "basic.go", "runtime", false)
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	fn := mod.NamedFunction("runtime.zeroInitPSRAM")
	if fn.IsNil() || fn.IsDeclaration() {
		t.Fatal("runtime.zeroInitPSRAM: no function body")
	}
	ir := fn.String()
	for want, count := range map[string]int{
		`store volatile i32 1515870810, `:                            1, // 0x5A5A5A5A
		`store volatile i32 0, `:                                     1,
		`load volatile i32, .*\n.* = icmp ne i32 %\d+, 1515870810\n`: 1,
		`load volatile i32, .*\n.* = icmp ne i32 %\d+, 0\n`:          1,
	} {
		if got := len(regexp.MustCompile(want).FindAllString(ir, -1)); got != count {
			t.Errorf("got %d of %q, want %d:\n%s", got, want, count, ir)
		}
	}
}

func TestReflectMethodRetentionMarkers(t *testing.T) {
	mod, errs := testCompilePackage(t, &compileopts.Options{Target: "wasm"}, "reflect-method-dce.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	for _, tc := range []struct {
		name  string
		names string
		all   bool
	}{
		{"constantValue", "Keep", false},
		{"constantType", "Keep", false},
		{"multipleNames", "Keep Other", false},
		{"invalidName", "", false},
		{"unexportedName", "", false},
		{"dynamicValue", "", true},
		{"dynamicType", "", true},
		{"indexedValue", "", true},
		{"indexedType", "", true},
		{"invokedMethod", "", true},
		{"invokedMethodByName", "Keep", false},
		{"promotedMethodByName", "Keep", false},
		{"boundValue", "", true},
		{"escapedValue", "", true},
		{"escapedType", "", true},
		{"methodExpression", "", true},
		{"typeMethodExpression", "", true},
		{"iterateValue", "", true},
		{"iterateType", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := mod.NamedFunction("main." + tc.name)
			if fn.IsNil() {
				t.Fatal("missing lookup function")
			}
			all := fn.GetStringAttributeAtIndex(-1, "tinygo-reflect-method")
			names := fn.GetStringAttributeAtIndex(-1, "tinygo-reflect-method-names")
			if got := !all.IsNil(); got != tc.all {
				t.Errorf("all-method marker = %v, want %v", got, tc.all)
			}
			if !tc.all && names.IsNil() {
				t.Fatal("missing constant-name marker")
			}
			if fn.GetStringAttributeAtIndex(-1, "tinygo-reflect-makefunc").IsNil() {
				t.Error("missing bound-method adapter marker")
			}
			if !names.IsNil() {
				if got := names.GetStringValue(); got != tc.names {
					t.Errorf("method names = %q, want %q", got, tc.names)
				}
			}
		})
	}

	shared := mod.NamedFunction("(reflect.Value).MethodByName")
	if shared.IsNil() {
		t.Fatal("missing shared MethodByName implementation")
	}
	for _, kind := range []string{"tinygo-reflect-method", "tinygo-reflect-method-names", "tinygo-reflect-makefunc"} {
		if !shared.GetStringAttributeAtIndex(-1, kind).IsNil() {
			t.Errorf("shared MethodByName implementation has %s", kind)
		}
	}
	// Function values in package variables call only these functions after interp.
	for _, name := range []string{
		"(reflect.Type).MethodByName$bound",
		"(reflect.Type).MethodByName$thunk",
		"(reflect.Value).MethodByName$bound",
		"(reflect.Value).MethodByName$thunk",
	} {
		fn := mod.NamedFunction(name)
		if fn.IsNil() {
			t.Errorf("missing %s", name)
			continue
		}
		for _, kind := range []string{"tinygo-reflect-method", "tinygo-reflect-makefunc"} {
			if fn.GetStringAttributeAtIndex(-1, kind).IsNil() {
				t.Errorf("%s has no %s", name, kind)
			}
		}
	}

	wrappers := 0
	for fn := range llvmutil.Functions(mod) {
		if !strings.HasPrefix(fn.Name(), "(struct{reflect.Value}).") || fn.BasicBlocksCount() == 0 {
			continue
		}
		wrappers++
		for _, kind := range []string{"tinygo-reflect-method", "tinygo-reflect-method-names", "tinygo-reflect-makefunc"} {
			if !fn.GetStringAttributeAtIndex(-1, kind).IsNil() {
				t.Errorf("reflection wrapper %s has %s", fn.Name(), kind)
			}
		}
	}
	if wrappers == 0 {
		t.Fatal("no reflection wrappers were compiled")
	}
}

// TestRawSyscallNoError checks that unix.RawSyscallNoError is not lowered like
// unix.RawSyscall, which would add errno handling and change r1.
func TestRawSyscallNoError(t *testing.T) {
	t.Parallel()

	options := &compileopts.Options{GOOS: "linux", GOARCH: "amd64"}
	mod, errs := testCompilePackage(t, options, "syscall-noerror.go")
	if len(errs) != 0 {
		for _, err := range errs {
			t.Error(err)
		}
		return
	}
	defer mod.Dispose()

	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	fn := mod.NamedFunction("main.main")
	if fn.IsNil() {
		t.Fatal("main.main not found")
	}
	ir := fn.String()
	if !strings.Contains(ir, `inteldialect "syscall"`) {
		t.Error("RawSyscallNoError was not lowered to an inline syscall")
	}
	if strings.Contains(ir, "syscallError") {
		t.Error("RawSyscallNoError was lowered with errno handling")
	}
}

// Imports can be used as function values, //export functions cannot.
func TestImportFuncValue(t *testing.T) {
	t.Parallel()

	options := &compileopts.Options{Target: "wasm"}
	mod, errs := testCompilePackage(t, options, "wasmimport-funcvalue.go")
	defer mod.Dispose()
	for _, err := range errs {
		t.Error(err)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	// Each wrapper takes the import parameters plus a context pointer.
	for _, name := range []string{"voidimport", "intimport"} {
		importFn := mod.NamedFunction("main." + name)
		wrapper := mod.NamedFunction("main." + name + "$funcvalue")
		if importFn.IsNil() || wrapper.IsNil() {
			t.Errorf("%s: missing import (%t) or wrapper (%t)", name, importFn.IsNil(), wrapper.IsNil())
			continue
		}
		if got, want := len(wrapper.Params()), len(importFn.Params())+1; got != want {
			t.Errorf("%s: wrapper has %d parameters, want %d", name, got, want)
		}
		if wrapper.IsDeclaration() {
			t.Errorf("%s: wrapper has no body", name)
			continue
		}
		called := false
		for inst := wrapper.EntryBasicBlock().FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if !inst.IsACallInst().IsNil() && inst.CalledValue() == importFn {
				called = true
			}
		}
		if !called {
			t.Errorf("%s: wrapper does not call the import", name)
		}
	}

	_, errs = testCompilePackage(t, options, "export-funcvalue.go")
	if len(errs) != 1 {
		t.Fatalf("got %d errors for exported function value, want 1: %v", len(errs), errs)
	}
	if want := "cannot use an exported function as value: main.exported"; !strings.Contains(errs[0].Error(), want) {
		t.Errorf("got error %q, want it to contain %q", errs[0], want)
	}
}

func TestAggregateLocalDebugValue(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm", Opt: "z"}, "debug-locals.go", true)
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	ir := mod.NamedFunction("main.sliceLocal").String()
	if strings.Contains(ir, "#dbg_value({ ptr, i32, i32 }") {
		t.Errorf("slice debug value is a whole aggregate:\n%s", ir)
	}
	for _, frag := range []string{"DW_OP_LLVM_fragment, 0, 32", "DW_OP_LLVM_fragment, 32, 32", "DW_OP_LLVM_fragment, 64, 32"} {
		if !strings.Contains(ir, frag) {
			t.Errorf("slice debug value has no %s piece:\n%s", frag, ir)
		}
	}
	if !strings.Contains(ir, "#dbg_value(ptr %slice.ptr,") || !strings.Contains(ir, "#dbg_value(i32 %slice.len,") {
		t.Errorf("slice debug value does not use the insertvalue operands:\n%s", ir)
	}
	ir = mod.NamedFunction("main.addrLocal").String()
	if !strings.Contains(ir, "!DIExpression(DW_OP_deref)") {
		t.Errorf("address-taken local has no memory location:\n%s", ir)
	}
	ir = mod.NamedFunction("main.copyBig").String()
	all := mod.String()
	sp := regexp.MustCompile(`(?m)^(![0-9]+) = distinct !DISubprogram\(name: "main.copyBig"`).FindStringSubmatch(all)
	id := regexp.MustCompile(`(?m)^(![0-9]+) = !DILocalVariable\(name: "c", scope: ` + regexp.QuoteMeta(sp[1]) + `,`).FindStringSubmatch(all)
	if id == nil {
		t.Error("missing debug info for local c")
	} else {
		for _, line := range regexp.MustCompile(`#dbg_value\(ptr %[^,]+, `+regexp.QuoteMeta(id[1])+`,`).FindAllString(ir, -1) {
			if !strings.HasPrefix(line, "#dbg_value(ptr %c,") {
				t.Errorf("local c is described by other memory, which may die first: %s", line)
			}
		}
	}
	ir = mod.NamedFunction("main.captured").String()
	if !strings.Contains(ir, "!DIExpression(DW_OP_deref)") {
		t.Errorf("captured local has no memory location:\n%s", ir)
	}
	ir = mod.NamedFunction("main.singleField").String()
	if !strings.Contains(ir, "#dbg_value(%main.one %") {
		t.Errorf("single field struct local has no value:\n%s", ir)
	}
}

func TestUnoptimizedDebugSlots(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm"}, "debug-locals.go", true)
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	// Codegen at -O0 loses values in reused registers, so locals and
	// parameters are described by a stack slot.
	ir := mod.NamedFunction("main.sliceLocal").String()
	for _, name := range []string{"n", "s"} {
		if !regexp.MustCompile(`#dbg_value\(ptr %` + name + `\.debug, ![0-9]+, !DIExpression\(DW_OP_deref\)`).MatchString(ir) {
			t.Errorf("%s has no stack slot:\n%s", name, ir)
		}
	}
	if !strings.Contains(ir, "#dbg_value(i32 %n,") {
		t.Errorf("parameter n has no register location before its slot is written:\n%s", ir)
	}
}

func TestDebugFunctionTypes(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm"}, "debug-locals.go", true)
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	ir := mod.String()
	node := func(id string) string {
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(id) + ` = (.*)$`).FindStringSubmatch(ir)
		if m == nil {
			t.Fatalf("missing metadata %s", id)
		}
		return m[1]
	}
	ref := func(s, field string) string {
		m := regexp.MustCompile(field + `: (![0-9]+)`).FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("no %s in %s", field, s)
		}
		return m[1]
	}
	subprogram := func(name string) string {
		m := regexp.MustCompile(`(?m)^.*DISubprogram\(name: "` + regexp.QuoteMeta(name) + `".*$`).FindString(ir)
		if m == "" {
			t.Fatalf("missing subprogram %s", name)
		}
		return m
	}
	returnType := func(name string) string {
		types := node(ref(node(ref(subprogram(name), "type")), "types"))
		first := strings.TrimSpace(strings.Split(strings.TrimSuffix(strings.TrimPrefix(types, "!{"), "}"), ",")[0])
		if first == "null" || first == "" {
			return "null"
		}
		return node(first)
	}
	if rt := returnType("main.noParams"); !strings.Contains(rt, `name: "int"`) {
		t.Errorf("noParams return type is %s, want int", rt)
	}
	if rt := returnType("main.twoResults"); !strings.Contains(rt, "DW_TAG_structure_type") {
		t.Errorf("twoResults return type is %s, want a struct", rt)
	}
	if rt := returnType("main.use"); rt != "null" {
		t.Errorf("use return type is %s, want null", rt)
	}
	if strings.Contains(ir, "isOptimized: true") {
		t.Error("debug info says optimized for an unoptimized build")
	}
	m := regexp.MustCompile(`DILocalVariable\(name: "s", scope: ![0-9]+, file: ![0-9]+, line: [0-9]+, type: (![0-9]+)`).FindStringSubmatch(ir)
	if m == nil {
		t.Fatal("missing debug info for generic local s")
	}
	if typ := node(m[1]); !strings.Contains(typ, `name: "int"`) {
		t.Errorf("generic local s has type %s, want int", typ)
	}
	if n := strings.Count(ir, `DW_TAG_typedef, name: "main.node[int]"`); n != 1 {
		t.Errorf("found %d typedefs for main.node[int], want 1", n)
	}
	for _, name := range []string{"gs", "gf", "gi"} {
		if !strings.Contains(ir, `DILocalVariable(name: "`+name+`"`) {
			t.Errorf("missing debug info for generic local %s", name)
		}
	}
	m = regexp.MustCompile(`DILocalVariable\(name: "gs", scope: ![0-9]+, file: ![0-9]+, line: [0-9]+, type: (![0-9]+)`).FindStringSubmatch(ir)
	if m != nil {
		elems := node(ref(node(m[1]), "elements"))
		if field := regexp.MustCompile(`![0-9]+`).FindString(elems); field == "" || !strings.Contains(node(field), `name: "value"`) {
			t.Errorf("generic local gs has elements %s, want field value", elems)
		}
	}
}

// TestDebugValueInvariants checks that debug info never describes a variable
// with a whole aggregate value of more than one scalar, which codegen turns
// into wrong locations.
func TestDebugValueInvariants(t *testing.T) {
	mod, errs := testCompilePackageWithDebug(t, &compileopts.Options{Target: "wasm"}, "debug-locals.go", true)
	defer mod.Dispose()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}
	ir := mod.String()
	singleScalar := regexp.MustCompile(`^(\{ [^{}\[\], ]+ \}|\[1 x [^{}\[\], ]+\]) `)
	if strings.Contains(ir, `DILocalVariable(name: "global"`) {
		t.Error("package-level variable has a local debug variable")
	}
	for line := range strings.Lines(ir) {
		_, rest, ok := strings.Cut(line, "#dbg_value(")
		if !ok || !(strings.HasPrefix(rest, "{") || strings.HasPrefix(rest, "[") || strings.HasPrefix(rest, "%")) {
			continue
		}
		if strings.HasPrefix(rest, "%") && !strings.HasPrefix(rest, "%main.") && !strings.HasPrefix(rest, "%runtime.") {
			continue
		}
		if singleScalar.MatchString(rest) {
			continue
		}
		if name, _, _ := strings.Cut(rest, " "); strings.HasPrefix(name, "%") {
			if typ := mod.GetTypeByName(strings.Trim(name[1:], `"`)); !typ.IsNil() {
				if count, exceeded := aggregateValueCountLimit(typ, 0, 1); !exceeded && count == 1 {
					continue
				}
			}
		}
		if !strings.Contains(rest, " undef, ") && !strings.Contains(rest, " poison, ") {
			t.Errorf("debug value describes a whole aggregate: %s", strings.TrimSpace(line))
		}
	}
}
