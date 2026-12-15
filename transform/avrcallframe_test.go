package transform_test

import (
	"testing"

	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

func TestAVRReserveCallFrame(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/avrcallframe", func(mod llvm.Module) {
		transform.AVRReserveCallFrame(mod)
	})
}
