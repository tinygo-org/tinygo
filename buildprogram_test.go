package main

import (
	"testing"

	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/compileopts"
)

// buildProgram builds the program at path and returns the path of its binary.
func buildProgram(t *testing.T, path string, options compileopts.Options) string {
	t.Helper()
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	result, err := builder.Build(path, config.DefaultBinaryExtension(), t.TempDir(), config)
	if err != nil {
		t.Fatal("failed to build binary:", err)
	}
	return result.Binary
}
