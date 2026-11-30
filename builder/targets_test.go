package builder

import (
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/compiler"
	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/loader"
)

// TestTargetsTypeCheck type-checks a program for every target that is not
// inheritable-only, because tinygo build -target accepts all of them.
func TestTargetsTypeCheck(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks every target")
	}
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join(goenv.Get("TINYGOROOT"), "targets"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			config, err := NewConfig(&compileopts.Options{Target: name, Semaphore: sema})
			if err != nil {
				t.Fatal(err)
			}
			if config.Target.InheritableOnly {
				t.Skip("inheritable-only")
			}
			machine, err := compiler.NewTargetMachine(&compiler.Config{
				Triple:          config.Triple(),
				CPU:             config.CPU(),
				Features:        config.Features(),
				ABI:             config.ABI(),
				GOOS:            config.GOOS(),
				GOARCH:          config.GOARCH(),
				CodeModel:       config.CodeModel(),
				RelocationModel: config.RelocationModel(),
			})
			if err != nil {
				t.Fatal(err)
			}
			defer machine.Dispose()
			program, err := loader.Load(config, "examples/empty", types.Config{Sizes: compiler.Sizes(machine)})
			if err != nil {
				t.Fatal(err)
			}
			if err := program.Parse(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
