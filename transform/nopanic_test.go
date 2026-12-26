package transform_test

import (
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

// Unproven //go:nopanic checks fail the build at every optimizing level. At
// -opt=0 nothing is proven, so the checks stay and panic as usual.
func TestNoPanicOptLevels(t *testing.T) {
	t.Parallel()
	for _, opt := range []string{"0", "1", "2", "s", "z"} {
		t.Run(opt, func(t *testing.T) {
			t.Parallel()
			ctx := llvm.NewContext()
			defer ctx.Dispose()
			buf, err := llvm.NewMemoryBufferFromFile("testdata/nopanic.ll")
			if err != nil {
				t.Fatal(err)
			}
			mod, err := ctx.ParseIR(buf)
			if err != nil {
				t.Fatal(err)
			}
			defer mod.Dispose()

			errs := transform.Optimize(mod, &compileopts.Config{
				Options: &compileopts.Options{Opt: opt},
				Target:  &compileopts.TargetSpec{},
			})
			if opt == "0" {
				if len(errs) != 0 {
					t.Fatal(errs)
				}
				for _, name := range []string{"main.proven", "main.unproven"} {
					if fn := mod.NamedFunction(name).String(); !strings.Contains(fn, "call void @runtime.lookupPanic(") {
						t.Errorf("%s does not call runtime.lookupPanic:\n%s", name, fn)
					}
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "//go:nopanic check is not proven in main.unproven") {
				t.Fatalf("expected one nopanic error in main.unproven, got %v", errs)
			}
		})
	}
}
