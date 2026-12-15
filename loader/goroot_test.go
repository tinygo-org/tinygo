package loader

import (
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

func TestPathsToOverrideCryptoTLS(t *testing.T) {
	for _, tc := range []struct {
		target  string
		tags    []string
		thinTLS bool
	}{
		{"wasm", nil, true},
		{"wasm", []string{"tinygo.gotls"}, false},
		{"wasip1", nil, true},
		{"wasip1", []string{"tinygo.gotls"}, false},
		{"cortex-m-qemu", nil, true},
	} {
		options := &compileopts.Options{Target: tc.target, Tags: tc.tags}
		spec, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatal(err)
		}
		config := &compileopts.Config{Options: options, Target: spec}
		_, thinTLS := pathsToOverride(config)["crypto/tls/"]
		if thinTLS != tc.thinTLS {
			t.Errorf("%s %v: TinyGo crypto/tls selected = %v, want %v", tc.target, tc.tags, thinTLS, tc.thinTLS)
		}
	}
}
