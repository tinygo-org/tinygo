package transform_test

import (
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

func TestCreateStackSizeLoads(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/stacksize", func(mod llvm.Module) {
		// Run optimization pass.
		_, err := transform.CreateStackSizeLoads(mod, &compileopts.Config{
			Options: &compileopts.Options{},
			Target: &compileopts.TargetSpec{
				DefaultStackSize: 1024,
			},
		})
		if err != nil {
			t.Error(err)
		}
	})
}

func TestCreateStackSizeLoadsMisaligned(t *testing.T) {
	t.Parallel()
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/stacksize.ll")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()
	_, err = transform.CreateStackSizeLoads(mod, &compileopts.Config{
		Options: &compileopts.Options{},
		Target:  &compileopts.TargetSpec{Triple: "thumbv7m-unknown-unknown-eabi", DefaultStackSize: 1028},
	})
	if want := "stack size 1028 must be a multiple of 8 for thumbv7m-unknown-unknown-eabi"; err == nil || err.Error() != want {
		t.Errorf("unexpected error: %v, want %q", err, want)
	}
}
