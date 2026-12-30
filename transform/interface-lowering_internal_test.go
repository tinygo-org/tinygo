package transform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

func TestRetainedTypecodePrefix16Bit(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("typecode")
	defer mod.Dispose()
	mod.SetDataLayout("e-p:16:8-i16:8")
	td := llvm.NewTargetData(mod.DataLayout())
	defer td.Dispose()
	i8, i16 := ctx.Int8Type(), ctx.Int16Type()
	ptr := llvm.PointerType(i8, 0)
	field := llvm.ConstInt(i8, 34, false)
	init := ctx.ConstStruct([]llvm.Value{llvm.ConstNull(ptr), field}, false)
	old := llvm.AddGlobal(mod, init.Type(), "descriptor")
	old.SetInitializer(init)
	raw := llvm.AddGlobal(mod, ptr, "raw")
	raw.SetInitializer(old)

	p := lowerInterfacesPass{mod: mod, ctx: ctx, targetData: td, uintptrType: i16}
	kind := p.removeTypecodePrefix(&typeInfo{typecode: old}, []llvm.Value{field})
	storage := mod.NamedGlobal("descriptor")
	if storage.Alignment() < 4 || kind != llvm.ConstGEP(i8, storage, []llvm.Value{llvm.ConstInt(i16, 4, false)}) {
		t.Fatalf("kind pointer is not tag-aligned: %v in %v", kind, storage)
	}
	if raw.Initializer() != llvm.ConstGEP(i8, storage, []llvm.Value{llvm.ConstInt(i16, 2, false)}) {
		t.Fatalf("original base is not two bytes before the kind: %v", raw)
	}
}

func TestOptimizeInterfacesIndirectABIRoots(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("indirect-abi-roots")
	defer mod.Dispose()
	builder := mod.NewBuilder()
	defer builder.Dispose()

	for _, name := range []string{"dead", "retained"} {
		fn := llvm.AddFunction(mod, name, llvm.FunctionType(ctx.VoidType(), nil, false))
		fn.SetLinkage(llvm.InternalLinkage)
		builder.SetInsertPointAtEnd(ctx.AddBasicBlock(fn, "entry"))
		builder.CreateRetVoid()
		llvmutil.AppendToGlobal(mod, indirectABIRoots, fn)
		llvmutil.AppendToGlobal(mod, "llvm.used", fn)
		if name == "retained" {
			llvmutil.AppendToGlobal(mod, "llvm.used", fn)
		}
	}

	config := &compileopts.Config{Options: &compileopts.Options{}}
	if err := optimizeInterfaces(mod, config); err != nil {
		t.Fatal(err)
	}
	if !mod.NamedFunction("dead").IsNil() {
		t.Fatal("function with only a temporary ABI root survived")
	}
	retained := mod.NamedFunction("retained")
	roots := mod.NamedGlobal(indirectABIRoots)
	if retained.IsNil() || roots.IsNil() || roots.Initializer().Operand(0) != retained {
		t.Fatal("temporary ABI root for the independently retained function was lost")
	}
}

func TestUsesReflectMethods(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		path     string
		constant bool
		want     bool
	}{
		{
			name: "unused marker",
			path: "testdata/reflect-method-unused.ll",
		},
		{
			name: "used marker",
			path: "testdata/reflect-method-used.ll",
			want: true,
		},
		{
			name:     "unused constant-name marker",
			path:     "testdata/reflect-method-unused.ll",
			constant: true,
		},
		{
			name:     "used constant-name marker",
			path:     "testdata/reflect-method-used.ll",
			constant: true,
			want:     true,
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

			if tc.constant {
				fn := mod.FirstFunction()
				fn.RemoveStringAttributeAtIndex(-1, "tinygo-reflect-method")
				fn.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", ""))
			}
			if got := analyzeReflection(mod, beforeInterfaceLowering).methods; got != tc.want {
				t.Errorf("usesReflectMethods() = %v, want %v", got, tc.want)
			}
			if got := analyzeReflection(mod, afterInterfaceLowering).methods; got != tc.want {
				t.Errorf("reachable reflection = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReflectMethodFunctionDCE(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		names  string
		marked bool
		all    bool
		direct bool
		nested bool
		root   string
		want   []bool
	}{
		{"unused", "", false, false, false, false, "", []bool{false, false, false}},
		{"invalid name", "", true, false, false, false, "", []bool{false, false, false}},
		{"constant name", "Keep", true, false, false, false, "", []bool{true, false, false}},
		{"multiple names", "Keep Other", true, false, false, false, "", []bool{true, true, false}},
		{"dynamic name", "", true, true, false, false, "", []bool{true, true, false}},
		{"unexported dispatch", "Keep", true, false, true, false, "", []bool{true, true, true}},
		{"nested reflection", "Keep", true, false, false, true, "", []bool{true, true, false}},
		{"temporary ABI root", "Keep", true, false, false, false, "temporary", []bool{true, false, false}},
		{"permanent ABI root", "Keep", true, false, false, false, "permanent", []bool{true, true, false}},
		{"exported ABI root", "Keep", true, false, false, false, "exported", []bool{true, true, false}},
		{"called ABI root", "Keep", true, false, false, false, "direct", []bool{true, true, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := ctx.NewModule("reflect-method-dce")
			defer mod.Dispose()
			builder := mod.NewBuilder()
			defer builder.Dispose()
			uintptrType := ctx.Int64Type()
			ptrType := llvm.PointerType(ctx.Int8Type(), 0)
			p := lowerInterfacesPass{
				ctx:         ctx,
				mod:         mod,
				builder:     builder,
				uintptrType: uintptrType,
				ptrType:     ptrType,
			}

			lookup := llvm.AddFunction(mod, "lookup", llvm.FunctionType(ctx.VoidType(), nil, false))
			if tc.all {
				lookup.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method", ""))
			} else if tc.marked {
				lookup.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", tc.names))
			}
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(lookup, "entry"))
			builder.CreateRetVoid()
			dead := llvm.AddFunction(mod, "dead", lookup.GlobalValueType())
			dead.SetLinkage(llvm.InternalLinkage)
			dead.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method", ""))
			dead.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-method-names", "Other"))
			dead.AddFunctionAttr(ctx.CreateStringAttribute("tinygo-reflect-makefunc", ""))
			builder.SetInsertPointAtEnd(ctx.AddBasicBlock(dead, "entry"))
			builder.CreateRetVoid()
			if tc.root != "" {
				llvmutil.AppendToGlobal(mod, "llvm.used", dead)
				llvmutil.AppendToGlobal(mod, "tinygo.indirect-abi", dead)
				switch tc.root {
				case "permanent":
					llvmutil.AppendToGlobal(mod, "llvm.used", dead)
				case "exported":
					dead.SetLinkage(llvm.ExternalLinkage)
				case "direct":
					builder.SetInsertPointBefore(lookup.EntryBasicBlock().LastInstruction())
					builder.CreateCall(dead.GlobalValueType(), dead, nil, "")
				}
			}
			var signatures, functions []llvm.Value
			for _, name := range []string{"Keep", "Other", "Example.hidden"} {
				signature := llvm.AddGlobal(mod, ctx.Int8Type(), "reflect/types.signature:"+name+":func:{}{}")
				signature.SetInitializer(llvm.ConstNull(ctx.Int8Type()))
				signatures = append(signatures, signature)
				fn := llvm.AddFunction(mod, name, llvm.FunctionType(ctx.VoidType(), nil, false))
				fn.SetLinkage(llvm.InternalLinkage)
				builder.SetInsertPointAtEnd(ctx.AddBasicBlock(fn, "entry"))
				if name == "Example.hidden" || name == "Keep" && tc.nested {
					builder.CreateCall(dead.GlobalValueType(), dead, nil, "")
				}
				builder.CreateRetVoid()
				functions = append(functions, llvm.ConstPtrToInt(fn, uintptrType))
				if tc.direct && name == "Example.hidden" {
					dispatch := llvm.AddGlobal(mod, ptrType, "interface-dispatch")
					dispatch.SetInitializer(fn)
				}
			}
			field := ctx.ConstStruct([]llvm.Value{
				llvm.ConstInt(uintptrType, 3, false),
				llvm.ConstArray(ptrType, signatures),
				llvm.ConstArray(ptrType, signatures),
				llvm.ConstArray(ptrType, signatures),
				llvm.ConstArray(uintptrType, functions),
			}, false)
			descriptor := ctx.ConstStruct([]llvm.Value{field}, false)
			global := llvm.AddGlobal(mod, descriptor.Type(), "reflect/types.type:named:target")
			global.SetInitializer(descriptor)
			restoreRoots := suspendIndirectABIRoots(mod)
			beforeAnalysis := mod.String()
			usage := analyzeReflection(mod, afterInterfaceLowering)
			p.methodFuncNames = usage.methodNames
			if mod.String() != beforeAnalysis {
				t.Error("reflection analysis changed the module")
			}
			if usage.methods != tc.marked {
				t.Errorf("reachable reflection = %v, want %v", usage.methods, tc.marked)
			}
			if got, want := usage.makeFunc, tc.nested || tc.direct || tc.root == "permanent" || tc.root == "exported" || tc.root == "direct"; got != want {
				t.Errorf("reachable MakeFunc = %v, want %v", got, want)
			}
			filtered := p.filterMethodFunctions(field)
			functionArray := builder.CreateExtractValue(filtered, 4, "")
			if fn := builder.CreateExtractValue(functionArray, 2, ""); !fn.IsNull() {
				t.Error("unexported reflected function pointer was retained")
			}
			for i := range 4 {
				if got, want := builder.CreateExtractValue(filtered, i, ""), builder.CreateExtractValue(field, i, ""); got.C != want.C {
					t.Errorf("method metadata field %d changed", i)
				}
			}
			global.SetInitializer(ctx.ConstStruct([]llvm.Value{filtered}, false))
			po := llvm.NewPassBuilderOptions()
			defer po.Dispose()
			if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, po); err != nil {
				t.Fatal(err)
			}
			restoreRoots()
			for i, name := range []string{"Keep", "Other", "Example.hidden"} {
				if got := !mod.NamedFunction(name).IsNil(); got != tc.want[i] {
					t.Errorf("method %s retained = %v, want %v", name, got, tc.want[i])
				}
			}
		})
	}
}

func TestUsesReflectMakeFunc(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		root string
		want bool
	}{
		{
			name: "unused marker",
			path: "testdata/reflect-makefunc-unused.ll",
		},
		{
			name: "used marker",
			path: "testdata/reflect-makefunc-used.ll",
			want: true,
		},
		{
			name: "MakeFunc function value",
			path: "testdata/reflect-makefunc-used.ll",
			root: "function value",
			want: true,
		},
		{
			name: "exported marker",
			path: "testdata/reflect-makefunc-unused.ll",
			root: "exported",
			want: true,
		},
		{
			name: "temporary ABI root",
			path: "testdata/reflect-makefunc-unused.ll",
			root: "temporary",
		},
		{
			name: "permanent ABI root",
			path: "testdata/reflect-makefunc-unused.ll",
			root: "permanent",
			want: true,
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

			switch tc.root {
			case "":
			case "function value":
				fn := mod.NamedFunction("used")
				fn.RemoveStringAttributeAtIndex(-1, "tinygo-reflect-makefunc")
				fn.SetName("reflect.MakeFunc")
			default:
				fn := mod.NamedFunction("unused")
				llvmutil.AppendToGlobal(mod, "llvm.used", fn)
				llvmutil.AppendToGlobal(mod, "tinygo.indirect-abi", fn)
				switch tc.root {
				case "exported":
					fn.SetLinkage(llvm.ExternalLinkage)
				case "permanent":
					llvmutil.AppendToGlobal(mod, "llvm.used", fn)
				}
			}
			restoreRoots := suspendIndirectABIRoots(mod)
			defer restoreRoots()
			if got := analyzeReflection(mod, afterInterfaceLowering).makeFunc; got != tc.want {
				t.Errorf("usesReflectMakeFunc() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPruneUnusedReflectMakeFunc(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		root string
		want bool
	}{
		{"unused", "", false},
		{"exported marker", "exported", true},
		{"temporary ABI root", "temporary", false},
		{"independent LLVM root", "permanent", true},
		{"interface methodset", "interface", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			buf, err := llvm.NewMemoryBufferFromFile("testdata/reflect-makefunc-unused.ll")
			if err != nil {
				t.Fatal(err)
			}
			mod, err := ctx.ParseIR(buf)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()
			fn := mod.NamedFunction("unused")
			switch tc.root {
			case "exported":
				fn.SetLinkage(llvm.ExternalLinkage)
			case "temporary", "permanent":
				llvmutil.AppendToGlobal(mod, "llvm.used", fn)
				llvmutil.AppendToGlobal(mod, "tinygo.indirect-abi", fn)
				if tc.root == "permanent" {
					llvmutil.AppendToGlobal(mod, "llvm.used", fn)
				}
			case "interface":
				ptrType := llvm.PointerType(ctx.Int8Type(), 0)
				global := llvm.AddGlobal(mod, ptrType, "target$methodset")
				global.SetInitializer(llvm.ConstPointerCast(fn, ptrType))
			}

			restoreRoots := suspendIndirectABIRoots(mod)
			_, err = pruneDeadCodeBeforeInterfaceLowering(mod)
			restoreRoots()
			if err != nil {
				t.Fatal(err)
			}
			switch tc.root {
			case "temporary":
				if !mod.NamedFunction("unused").IsNil() {
					t.Error("dead indirect-ABI function survived")
				}
			case "permanent":
				fn := mod.NamedFunction("unused")
				if fn.IsNil() {
					t.Fatal("independently rooted indirect-ABI function was removed")
				}
				if count := llvmutil.GlobalReferenceCounts(mod, "llvm.used")[fn]; count != 2 {
					t.Errorf("llvm.used reference count = %d, want 2", count)
				}
				if count := llvmutil.GlobalReferenceCounts(mod, "tinygo.indirect-abi")[fn]; count != 1 {
					t.Errorf("temporary ABI reference count = %d, want 1", count)
				}
			}

			for _, name := range []string{
				"reflect/makefunc:func:{}{}",
				"internal/reflectlite.makeFuncCall",
			} {
				if got := !mod.NamedFunction(name).IsNil(); got != tc.want {
					t.Errorf("%s retained = %v, want %v", name, got, tc.want)
				}
			}
			const typeName = "reflect/types.type:named:unusedMakeFuncType"
			if got := !mod.NamedGlobal(typeName).IsNil(); got != tc.want {
				t.Errorf("%s retained = %v, want %v", typeName, got, tc.want)
			}
		})
	}
}

func TestUsesReflectStructOf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		path string
		want bool
	}{
		{"unused marker", "testdata/reflect-structof-unused.ll", false},
		{"used marker", "testdata/reflect-structof-used.ll", true},
	} {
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
			p := lowerInterfacesPass{mod: mod}
			if got := p.usesReflectStructOf(); got != tc.want {
				t.Errorf("usesReflectStructOf() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDropUncalledMethods(t *testing.T) {
	t.Parallel()

	const header = `
target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@"reflect/methods.Get()" = linkonce_odr constant i8 0
@"reflect/methods.Set()" = linkonce_odr constant i8 0
@"value$methodset" = linkonce_odr unnamed_addr constant { i32, [2 x ptr], { ptr, ptr } } { i32 2, [2 x ptr] [ptr @"reflect/methods.Get()", ptr @"reflect/methods.Set()"], { ptr, ptr } { ptr @"value.Get$invoke", ptr @"value.Set$invoke" } }
@"reflect/types.type:named:value" = linkonce_odr constant { ptr, i8, i8, i16, ptr } { ptr @"value$methodset", i8 34, i8 0, i16 0, ptr @"reflect/types.type:pointer:named:value" }, align 4
@"reflect/types.type:pointer:named:value" = linkonce_odr constant { ptr, i8, i8, i16, ptr } { ptr @"pointer:value$methodset", i8 -43, i8 0, i16 0, ptr getelementptr inbounds ({ ptr, i8, i8, i16, ptr }, ptr @"reflect/types.type:named:value", i32 0, i32 1) }, align 4
@"pointer:value$methodset" = linkonce_odr unnamed_addr constant { i32, [0 x ptr], {} } zeroinitializer

define internal void @"value.Get$invoke"(ptr %receiver, ptr %context) {
  ret void
}

define internal void @"value.Set$invoke"(ptr %receiver, ptr %context) {
  ret void
}

declare void @"getter.Get$invoke"(ptr, ptr, ptr) #0
declare void @"setter.Set$invoke"(ptr, ptr, ptr) #1

define internal { ptr, ptr } @runtime.composeInterface(ptr %typecode, ptr %value) {
  %1 = insertvalue { ptr, ptr } zeroinitializer, ptr %typecode, 0
  %2 = insertvalue { ptr, ptr } %1, ptr %value, 1
  ret { ptr, ptr } %2
}

attributes #0 = { "tinygo-invoke"="reflect/methods.Get()" "tinygo-methods"="reflect/methods.Get()" }
attributes #1 = { "tinygo-invoke"="reflect/methods.Set()" "tinygo-methods"="reflect/methods.Set()" }
`
	const callGet = `
define void @callGet(ptr %value, ptr %typecode) {
  call void @"getter.Get$invoke"(ptr %value, ptr %typecode, ptr undef)
  ret void
}
`
	const deadCallSet = `
define internal void @deadCallSet(ptr %value, ptr %typecode) {
  call void @"setter.Set$invoke"(ptr %value, ptr %typecode, ptr undef)
  ret void
}
`
	const boxValue = `
define ptr @boxValue() {
  ret ptr getelementptr inbounds ({ ptr, i8, i8, i16, ptr }, ptr @"reflect/types.type:named:value", i32 0, i32 1)
}
`
	const boxPointer = `
define ptr @boxPointer() {
  ret ptr getelementptr inbounds ({ ptr, i8, i8, i16, ptr }, ptr @"reflect/types.type:pointer:named:value", i32 0, i32 1)
}
`
	const compose = `
define { ptr, ptr } @compose(ptr %typecode, ptr %value) {
  %result = call { ptr, ptr } @runtime.composeInterface(ptr %typecode, ptr %value)
  ret { ptr, ptr } %result
}
`

	for _, tc := range []struct {
		name string
		ir   string
		get  bool
	}{
		{"no call", boxValue, false},
		{"called", boxValue + callGet + deadCallSet, true},
		{"only a pointer in an interface", boxPointer + callGet, false},
		{"value and pointer in an interface", boxPointer + boxValue + callGet, true},
		{"any type in an interface", boxPointer + callGet + compose, true},
		{"any type in an interface, found last", compose + boxPointer + callGet, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := parseTestIR(t, ctx, header+tc.ir)
			defer mod.Dispose()

			if _, err := pruneDeadCodeBeforeInterfaceLowering(mod); err != nil {
				t.Fatal(err)
			}
			if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
				t.Fatal("IR verification failed")
			}
			if got := !mod.NamedFunction("value.Get$invoke").IsNil(); got != tc.get {
				t.Errorf("Get retained = %v, want %v", got, tc.get)
			}
			if !mod.NamedFunction("value.Set$invoke").IsNil() {
				t.Error("Set retained without a reachable call")
			}
		})
	}
}

// A function type refers to the reflect.MakeFunc adapter, but the adapter does
// not keep the code that it calls without reflect.MakeFunc.
func TestMakeFuncAdapterReachability(t *testing.T) {
	t.Parallel()
	const ir = `
@"reflect/types.type:func:{}{}" = constant { [2 x i32], i8 } { [2 x i32] [i32 0, i32 ptrtoint (ptr @"reflect/makefunc:func:{}{}" to i32)], i8 24 }

define weak_odr void @"reflect/makefunc:func:{}{}"() {
  call void @readTypeData()
  ret void
}

define internal void @readTypeData() "tinygo-reads-type-data" {
  ret void
}

define internal void @makeFunc() "tinygo-reflect-makefunc" {
  ret void
}
`
	for _, tc := range []struct {
		name string
		ir   string
		want typeDataUsage
	}{
		{"unused", ir, typeDataUnused},
		{"used", ir + "define void @useMakeFunc() {\n  call void @makeFunc()\n  ret void\n}\n", typeDataRead},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod := parseTestIR(t, ctx, tc.ir)
			defer mod.Dispose()
			for _, stage := range []interfaceLoweringStage{beforeInterfaceLowering, afterInterfaceLowering} {
				if got := analyzeReflection(mod, stage).typeData; got != tc.want {
					t.Errorf("stage %v: type data usage = %v, want %v", stage, got, tc.want)
				}
			}
		})
	}
}

// A type descriptor can refer to a method that the program does not look up. An
// interface call in that method stays until interface lowering removes it.
func TestLowerUncalledMethod(t *testing.T) {
	t.Parallel()
	const ir = `
target datalayout = "e-m:e-p:32:32-i64:64-v128:64:128-a:0:32-n32-S64"
target triple = "armv7m-none-eabi"

@"reflect/methods.Run()" = linkonce_odr constant i8 0
@"reflect/methods.Set()" = linkonce_odr constant i8 0
@"value$methodset" = linkonce_odr unnamed_addr constant { i32, [1 x ptr], { ptr } } { i32 1, [1 x ptr] [ptr @"reflect/methods.Set()"], { ptr } { ptr @"value.Set$invoke" } }
@"reflect/types.type:named:value" = linkonce_odr constant { ptr, i8, i8, i16, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } } { ptr @"value$methodset", i8 34, i8 0, i16 0, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } { i32 1, [1 x ptr] [ptr @"reflect/methods.Run()"], [1 x ptr] zeroinitializer, [1 x ptr] zeroinitializer, [1 x i32] [i32 ptrtoint (ptr @run to i32)] } }, align 4

define internal void @"value.Set$invoke"(ptr %receiver, ptr %context) {
  ret void
}

declare void @"setter.Set$invoke"(ptr, ptr, ptr) #0

define void @runtime.nilPanic(ptr %context) {
  unreachable
}

define internal void @run(ptr %value, ptr %typecode) {
  call void @"setter.Set$invoke"(ptr %value, ptr %typecode, ptr undef)
  ret void
}

define ptr @boxValue() {
  ret ptr getelementptr inbounds ({ ptr, i8, i8, i16, { i32, [1 x ptr], [1 x ptr], [1 x ptr], [1 x i32] } }, ptr @"reflect/types.type:named:value", i32 0, i32 1)
}

define void @findMethod() "tinygo-reflect-method-names"="Other" {
  ret void
}

attributes #0 = { "tinygo-invoke"="reflect/methods.Set()" "tinygo-methods"="reflect/methods.Set()" }
`
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := parseTestIR(t, ctx, ir)
	defer mod.Dispose()

	usage, err := pruneDeadCodeBeforeInterfaceLowering(mod)
	if err != nil {
		t.Fatal(err)
	}
	if mod.NamedFunction("setter.Set$invoke").IsNil() {
		t.Fatal("the test needs an interface call that no code reaches")
	}
	config := &compileopts.Config{
		Target:  &compileopts.TargetSpec{},
		Options: &compileopts.Options{Opt: "2"},
	}
	if err := lowerInterfaces(mod, config, usage.methods); err != nil {
		t.Fatal(err)
	}
	if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
		t.Fatal("IR verification failed")
	}
}

func parseTestIR(t *testing.T, ctx llvm.Context, ir string) llvm.Module {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.ll")
	if err := os.WriteFile(path, []byte(ir), 0o666); err != nil {
		t.Fatal(err)
	}
	buf, err := llvm.NewMemoryBufferFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatalf("could not load module:\n%v", err)
	}
	return mod
}
