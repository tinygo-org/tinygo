package builder

import (
	"debug/elf"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/interp"
	"github.com/tinygo-org/tinygo/stacksize"
)

// -print-stacks reads the program module after its bitcode is written, so the
// module must outlive the output job on a target without automatic stack sizes.
func TestPrintStacksWithoutAutomaticStackSize(t *testing.T) {
	options := compileopts.Options{
		Target:                  "wasip1",
		Opt:                     "z",
		Semaphore:               sema,
		InterpTimeout:           60 * time.Second,
		InterpMaxLoopIterations: interp.DefaultMaxInterpBlockEntries,
		PrintStacks:             true,
	}
	target, err := compileopts.LoadTarget(&options)
	if err != nil {
		t.Fatal(err)
	}
	config := &compileopts.Config{Options: &options, Target: target}
	if config.AutomaticStackSize() {
		t.Fatal("wasip1 sizes stacks automatically, so this test no longer covers the case")
	}
	// Stack sizes cannot be computed for wasm, so an error is expected. A freed
	// module would crash here instead.
	if _, err := Build("examples/serial", "", t.TempDir(), config); err == nil {
		t.Log("built with -print-stacks")
	}
}

const selfRecursiveProgram = `package main

var sink int

//go:noinline
func recurse(n int) int {
	var buf [64]byte
	touch(&buf, n)
	if n == 0 {
		return int(buf[0])
	}
	r := recurse(n - 1)
	touch(&buf, r)
	return r + int(buf[n&63])
}

//go:noinline
func touch(b *[64]byte, n int) {
	b[n&63] = byte(n)
}

func main() {
	go func() {
		sink = recurse(40)
	}()
}
`

// A direct self-call has no relocation, see issue 7453.
func TestStackSizeSelfRecursion(t *testing.T) {
	for _, targetName := range []string{"pico", "pico2-w"} {
		t.Run(targetName, func(t *testing.T) {
			t.Parallel()
			tmpdir := t.TempDir()
			src := filepath.Join(tmpdir, "main.go")
			if err := os.WriteFile(src, []byte(selfRecursiveProgram), 0o644); err != nil {
				t.Fatal(err)
			}
			options := compileopts.Options{
				Target:                  targetName,
				Opt:                     "z",
				Debug:                   true,
				Semaphore:               sema,
				InterpTimeout:           60 * time.Second,
				InterpMaxLoopIterations: interp.DefaultMaxInterpBlockEntries,
			}
			target, err := compileopts.LoadTarget(&options)
			if err != nil {
				t.Fatal(err)
			}
			config := &compileopts.Config{Options: &options, Target: target}
			result, err := Build(src, filepath.Join(tmpdir, "main.elf"), tmpdir, config)
			if err != nil {
				t.Fatal(err)
			}
			f, err := elf.Open(result.Executable)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			functions, err := stacksize.CallGraph(f, nil)
			if err != nil {
				t.Fatal(err)
			}
			nodes := functions["main.recurse"]
			if len(nodes) != 1 {
				t.Fatalf("expected one main.recurse, got %d", len(nodes))
			}
			if _, sizeType, failedAt := nodes[0].StackSize(); sizeType != stacksize.Recursive || failedAt != nodes[0] {
				t.Errorf("got %s at %s, want recursive at main.recurse", sizeType, failedAt)
			}
		})
	}
}
