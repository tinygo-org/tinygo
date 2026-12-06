package loader

import (
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

func TestPathsToOverrideCryptoTLS(t *testing.T) {
	for _, tc := range []struct {
		target  string
		thinTLS bool
	}{
		{"wasm", false},
		{"wasip1", true},
		{"cortex-m-qemu", true},
	} {
		options := &compileopts.Options{Target: tc.target}
		spec, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatal(err)
		}
		config := &compileopts.Config{Options: options, Target: spec}
		_, thinTLS := pathsToOverride(config)["crypto/tls/"]
		if thinTLS != tc.thinTLS {
			t.Errorf("%s: TinyGo crypto/tls selected = %v, want %v", tc.target, thinTLS, tc.thinTLS)
		}
	}
}
