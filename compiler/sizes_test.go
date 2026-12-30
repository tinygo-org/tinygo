package compiler

import (
	"go/types"
	"testing"

	"tinygo.org/x/go-llvm"
)

// TestSizes checks that the Go type checker and LLVM agree on the size, the
// alignment and the field offsets of types.
func TestSizes(t *testing.T) {
	for _, test := range []struct{ triple, cpu, layout string }{
		{"avr", "atmega328p", ""},
		{"i386-unknown-linux", "pentium4", ""},
		{"thumbv7m-unknown-unknown-eabi", "cortex-m3", ""},
		{"x86_64-unknown-linux", "x86-64", ""},
		// LLVM 22 has no M68k backend. The layout is from computeM68kDataLayout
		// in llvm/lib/TargetParser/TargetDataLayout.cpp.
		{"m68k", "", "E-m:e-p:32:16:32-i8:8:8-i16:16:16-i32:16:32-n8:16:32-a:0:16-S16"},
	} {
		t.Run(test.triple, func(t *testing.T) {
			var targetData llvm.TargetData
			if test.layout != "" {
				targetData = llvm.NewTargetData(test.layout)
			} else {
				machine, err := NewTargetMachine(&Config{Triple: test.triple, CPU: test.cpu, CodeModel: "default", RelocationModel: "static"})
				if err != nil {
					t.Fatal(err)
				}
				defer machine.Dispose()
				targetData = machine.CreateTargetData()
			}
			defer targetData.Dispose()
			sizes := sizesFromLayout(targetData)
			ctx := llvm.NewContext()
			defer ctx.Dispose()

			i8, i64 := ctx.Int8Type(), ctx.Int64Type()
			float, double := ctx.FloatType(), ctx.DoubleType()
			ptr, uintptr := llvm.PointerType(i8, 0), ctx.IntType(targetData.PointerSize()*8)
			group := func(fields ...llvm.Type) llvm.Type { return ctx.StructType(fields, false) }

			for _, field := range []struct {
				typ      types.Type
				llvmType llvm.Type
			}{
				{types.Typ[types.Uint8], i8},
				{types.Typ[types.Int16], ctx.Int16Type()},
				{types.Typ[types.Int32], ctx.Int32Type()},
				{types.Typ[types.Int64], i64},
				{types.Typ[types.Uintptr], uintptr},
				{types.Typ[types.Float32], float},
				{types.Typ[types.Float64], double},
				{types.Typ[types.Complex64], group(float, float)},
				{types.Typ[types.Complex128], group(double, double)},
				{types.Typ[types.String], group(ptr, uintptr)},
				{types.Typ[types.UnsafePointer], ptr},
				{types.NewPointer(types.Typ[types.Int64]), ptr},
				{types.NewSlice(types.Typ[types.Int64]), group(ptr, uintptr, uintptr)},
				{types.NewArray(types.Typ[types.Int64], 3), llvm.ArrayType(i64, 3)},
				{types.NewStruct(nil, nil), group()},
				{types.NewStruct([]*types.Var{types.NewField(0, nil, "x", types.Typ[types.Int64], false)}, nil), group(i64)},
				{types.NewInterfaceType(nil, nil), group(ptr, ptr)},
				{types.NewSignatureType(nil, nil, nil, nil, nil, false), group(ptr, ptr)},
			} {
				typ := field.typ
				if got, want := sizes.Alignof(typ), int64(targetData.ABITypeAlignment(field.llvmType)); got != want {
					t.Errorf("alignment of %s is %d, LLVM has %d", typ, got, want)
				}

				// The second field shows the alignment, and the last the padding.
				fields := []*types.Var{
					types.NewField(0, nil, "a", types.Typ[types.Uint8], false),
					types.NewField(0, nil, "b", typ, false),
					types.NewField(0, nil, "c", types.Typ[types.Uint8], false),
				}
				structType := types.NewStruct(fields, nil)
				llvmStruct := group(i8, field.llvmType, i8)
				if got, want := sizes.Sizeof(structType), int64(targetData.TypeAllocSize(llvmStruct)); got != want {
					t.Errorf("size of %s is %d, LLVM has %d", structType, got, want)
				}
				for i, got := range sizes.Offsetsof(fields) {
					if want := int64(targetData.ElementOffset(llvmStruct, i)); got != want {
						t.Errorf("offset of field %d of %s is %d, LLVM has %d", i, structType, got, want)
					}
				}
			}
		})
	}
}
