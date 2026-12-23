package compiler

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

func TestBinOpCallProperties(t *testing.T) {
	t.Parallel()

	intType := types.Typ[types.Int]
	uintType := types.Typ[types.Uint]
	floatType := types.Typ[types.Float64]
	stringType := types.Typ[types.String]
	anyType := types.NewInterfaceType(nil, nil)
	intArray := types.NewArray(intType, 2)
	anyArray := types.NewArray(anyType, 2)

	for _, tc := range []struct {
		op        token.Token
		x, y      types.Type
		mayUnwind bool
	}{
		{token.ADD, intType, intType, false},
		{token.SUB, intType, intType, false},
		{token.MUL, intType, intType, false},
		{token.AND, intType, intType, false},
		{token.OR, intType, intType, false},
		{token.XOR, intType, intType, false},
		{token.AND_NOT, intType, intType, false},
		{token.LSS, intType, intType, false},
		{token.LEQ, intType, intType, false},
		{token.GTR, intType, intType, false},
		{token.GEQ, intType, intType, false},
		{token.EQL, intType, intType, false},
		{token.NEQ, intType, intType, false},
		{token.ADD, stringType, stringType, false},
		{token.EQL, stringType, stringType, false},
		{token.QUO, floatType, floatType, false},
		{token.SHL, intType, uintType, false},
		{token.SHR, intType, uintType, false},
		{token.EQL, intArray, intArray, false},
		{token.QUO, intType, intType, true},
		{token.REM, intType, intType, true},
		{token.QUO, uintType, uintType, true},
		{token.SHL, intType, intType, true},
		{token.SHR, intType, intType, true},
		{token.EQL, anyType, anyType, true},
		{token.NEQ, anyType, anyType, true},
		{token.EQL, anyArray, anyArray, true},
	} {
		instr := &ssa.BinOp{Op: tc.op, X: ssa.NewConst(nil, tc.x), Y: ssa.NewConst(nil, tc.y)}
		want := callProperties(0)
		if tc.mayUnwind {
			want = callMayUnwind
		}
		if got := (&context{}).instructionCallProperties(instr); got != want {
			t.Errorf("%s %s %s: got properties %d, want %d", tc.x, tc.op, tc.y, got, want)
		}
	}
}

func TestIndexCallProperties(t *testing.T) {
	t.Parallel()

	const src = `package p

var global [4]int

func array() [4]int                     { return global }

func arrayConst() int                   { return array()[1] }
func arrayVar(i int) int                { return array()[i] }
func globalConst() int                  { return global[1] }
func globalVar(i int) int               { return global[i] }
func pointerConst(p *[4]int) int        { return p[1] }
func sliceIndex(s []int) int            { return s[1] }
func sliceGlobalConst() []int           { return global[1:3] }
func sliceGlobalFull() []int            { return global[:] }
func sliceGlobalVar(n int) []int        { return global[1:n] }
func slicePointerConst(p *[4]int) []int { return p[1:3] }
func sliceSlice(s []int) []int          { return s[1:3] }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, _, err := ssautil.BuildPackage(&types.Config{}, fset, types.NewPackage("p", ""), []*ast.File{f}, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		fn        string
		mayUnwind bool
	}{
		{"arrayConst", false},
		{"arrayVar", true},
		{"globalConst", false},
		{"globalVar", true},
		{"pointerConst", true},
		{"sliceIndex", true},
		{"sliceGlobalConst", false},
		{"sliceGlobalFull", false},
		{"sliceGlobalVar", true},
		{"slicePointerConst", true},
		{"sliceSlice", true},
	} {
		var instrs []ssa.Instruction
		for _, block := range pkg.Func(tc.fn).Blocks {
			for _, instr := range block.Instrs {
				switch instr.(type) {
				case *ssa.Index, *ssa.IndexAddr, *ssa.Slice:
					instrs = append(instrs, instr)
				}
			}
		}
		if len(instrs) != 1 {
			t.Errorf("%s: got %d index or slice instructions, want 1", tc.fn, len(instrs))
			continue
		}
		want := callProperties(0)
		if tc.mayUnwind {
			want = callMayUnwind
		}
		if got := (&context{}).instructionCallProperties(instrs[0]); got != want {
			t.Errorf("%s: %s: got properties %d, want %d", tc.fn, instrs[0], got, want)
		}
	}
}

// A pointer from unsafe.Pointer has no nil check, so it can only panic where
// the runtime turns a memory fault into a panic.
func TestUnsafeAccessCallProperties(t *testing.T) {
	t.Parallel()

	const src = `package p

import "unsafe"

type pair struct{ a, b int }

func store(p unsafe.Pointer)         { *(*int)(p) = 1 }
func field(p unsafe.Pointer) int     { return (*pair)(p).b }
func index(p unsafe.Pointer) int     { return (*[4]int)(p)[1] }
func address(p unsafe.Pointer) *pair { return (*pair)(p) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, _, err := ssautil.BuildPackage(&types.Config{Importer: importer.Default()}, fset, types.NewPackage("p", ""), []*ast.File{f}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"store", "field", "index", "address"} {
		for _, faultsPanic := range []bool{false, true} {
			c := &context{faultsPanic: faultsPanic}
			got := callProperties(0)
			for _, block := range pkg.Func(name).Blocks {
				for _, instr := range block.Instrs {
					got |= c.instructionCallProperties(instr)
				}
			}
			want := callProperties(0)
			if faultsPanic && name != "address" {
				want = callMayUnwind
			}
			if got != want {
				t.Errorf("%s, faultsPanic %v: got properties %d, want %d", name, faultsPanic, got, want)
			}
		}
	}
}
