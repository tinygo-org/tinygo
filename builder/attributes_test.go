package builder

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/interp"
	"tinygo.org/x/go-llvm"
)

// Check that every function in a program has the standard attributes, including
// the functions that the compiler creates for reflect and asyncify.
func TestStandardAttributes(t *testing.T) {
	for _, targetName := range []string{"cortex-m-qemu", "wasip1"} {
		t.Run(targetName, func(t *testing.T) {
			t.Parallel()
			options := &compileopts.Options{
				Target:                  targetName,
				Opt:                     "z",
				Semaphore:               sema,
				InterpTimeout:           60 * time.Second,
				InterpMaxLoopIterations: interp.DefaultMaxInterpBlockEntries,
			}
			target, err := compileopts.LoadTarget(options)
			if err != nil {
				t.Fatal(err)
			}
			config := &compileopts.Config{Options: options, Target: target}
			outpath := filepath.Join(t.TempDir(), "typeassert-typeid.bc")
			program := filepath.Join(goenv.Get("TINYGOROOT"), "testdata", "typeassert-typeid.go")
			if _, err := Build(program, outpath, t.TempDir(), config); err != nil {
				t.Fatal(err)
			}

			ctx := llvm.NewContext()
			defer ctx.Dispose()
			mod, err := ctx.ParseBitcodeFile(outpath)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()
			want := map[string]string{
				"target-cpu":      config.CPU(),
				"target-features": config.Features(),
			}
			var missing []string
			for fn := mod.FirstFunction(); !fn.IsNil(); fn = llvm.NextFunction(fn) {
				if fn.IsDeclaration() {
					continue
				}
				ok := !fn.GetEnumFunctionAttribute(llvm.AttributeKindID("optsize")).IsNil() &&
					!fn.GetEnumFunctionAttribute(llvm.AttributeKindID("minsize")).IsNil()
				for kind, value := range want {
					attr := fn.GetStringAttributeAtIndex(-1, kind)
					ok = ok && !attr.IsNil() && attr.GetStringValue() == value
				}
				if !ok {
					missing = append(missing, fn.Name())
				}
			}
			if n := len(missing); n > 0 {
				if n > 10 {
					missing = append(missing[:10], "...")
				}
				t.Errorf("%d functions lack the standard attributes: %s", n, strings.Join(missing, ", "))
			}
		})
	}
}
