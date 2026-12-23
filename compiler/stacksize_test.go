package compiler

import (
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

func TestMisalignedStackSize(t *testing.T) {
	for _, file := range []string{"goroutine.go", "lenrange-wasmexport.go"} {
		options := &compileopts.Options{Target: "wasm"}
		target, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatal(err)
		}
		target.DefaultStackSize = 8200
		mod, errs := testCompileForTarget(t, options, target, file, "", false)
		mod.Dispose()
		if len(errs) == 0 {
			t.Errorf("%s compiled with a misaligned stack size", file)
		}
		for _, err := range errs {
			if !strings.Contains(err.Error(), "stack size 8200 must be a multiple of 16") {
				t.Errorf("%s: unexpected error: %v", file, err)
			}
		}
	}
}
