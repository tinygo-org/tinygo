package transform_test

import (
	"testing"

	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

func TestRemoveLenCapAssumes(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/assume", func(mod llvm.Module) {
		transform.RemoveLenCapAssumes(mod)
	})
}
