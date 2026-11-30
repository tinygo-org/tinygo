package compiler

import (
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"tinygo.org/x/go-llvm"
)

func TestSSAAlloc(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}

	mod, errs := testCompilePackageWithStackLimit(
		t, options, "ssa-alloc.go", false, 256,
	)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	defer mod.Dispose()

	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		heapAllocs int
	}{
		{"localCopy", 0},
		{"localSlice", 0},
		{"directArray", 0},
		{"localCall", 0},
		{"conditional", 0},
		{"escapingSlice", 1},
		{"escapingCall", 1},
		{"nestedCall", 1},
		{"loopAllocation", 1},
		{"budgetExact", 0},
		{"budgetExceeded", 1},
		{"single128", 0},
		{"scalarBool", 0},
		{"scalarInt", 0},
		{"scalarFloat", 0},
		{"scalarComplex", 0},
		{"scalarNamed", 0},
		{"pointerArray", 1},
		{"stringArray", 1},
		{"uintptrArray", 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checkSSAHeapAllocs(t, mod, tc.name, tc.heapAllocs)
		})
	}
}

func TestSSAAllocMaxStackAlloc(t *testing.T) {
	options := &compileopts.Options{Target: "wasm"}

	mod, errs := testCompilePackageWithStackLimit(
		t, options, "ssa-alloc.go", false, 64,
	)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	defer mod.Dispose()

	if err := llvm.VerifyModule(mod, llvm.ReturnStatusAction); err != nil {
		t.Fatal(err)
	}

	checkSSAHeapAllocs(t, mod, "single128", 1)
	checkSSAHeapAllocs(t, mod, "localCopy", 0)
}

func checkSSAHeapAllocs(t *testing.T, mod llvm.Module, name string, want int) {
	t.Helper()

	fn := mod.NamedFunction("main." + name)
	if fn.IsNil() {
		t.Fatalf("missing function %s", name)
	}

	ir := fn.String()
	got := strings.Count(ir, "@runtime.alloc(")

	if got != want {
		t.Errorf("heap allocations = %d, want %d:\n%s", got, want, ir)
	}
}
