package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

// -print-bounds finds checks by their calls to the panic helpers, so those
// calls must survive optimization.
func TestPrintBounds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	err := os.WriteFile(src, []byte(`package main

import "os"

var table = []int{1, 2, 3}

func main() { println(table[len(os.Args)]) }
`), 0o666)
	if err != nil {
		t.Fatal(err)
	}
	for _, opt := range []string{"1", "2", "s", "z"} {
		t.Run("opt="+opt, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "main.wasm")
			cmd := exec.Command(os.Args[0], "test-main", "build", "-target=wasip1", "-opt="+opt, `-print-bounds=[/\\]main\.go$`, "-o", out, src)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"TINYGOROOT="+goenv.Get("TINYGOROOT"),
				"GOPATH="+goenv.Get("GOPATH"),
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("build failed: %v\n%s", err, output)
			}
			if !strings.Contains(string(output), "main.go:7:") || !strings.Contains(string(output), "Found IsInBounds") {
				t.Errorf("bounds check in main.go not reported:\n%s", output)
			}
		})
	}
}
