package builder

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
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

// buildSelfRecursiveProgram returns the path of the ELF file.
func buildSelfRecursiveProgram(t *testing.T, targetName string) string {
	t.Helper()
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
	return result.Executable
}

// A direct self-call has no relocation, see issue 7453.
func TestStackSizeSelfRecursion(t *testing.T) {
	for _, targetName := range []string{"pico", "pico2-w"} {
		t.Run(targetName, func(t *testing.T) {
			t.Parallel()
			f, err := elf.Open(buildSelfRecursiveProgram(t, targetName))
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

func TestModifyStackSizesAlignment(t *testing.T) {
	t.Parallel()
	executable := buildSelfRecursiveProgram(t, "pico")
	data, _, err := getElfSectionData(executable, ".tinygo_stacksizes")
	if err != nil {
		t.Fatal(err)
	}
	loads := slices.Repeat([]string{"f"}, len(data)/4)
	sizes := map[string]functionStackSize{"f": {stackSize: 400, stackSizeType: stacksize.Bounded}}
	if err := modifyStackSizes(executable, loads, sizes); err != nil {
		t.Fatal(err)
	}
	data, _, err = getElfSectionData(executable, ".tinygo_stacksizes")
	if err != nil {
		t.Fatal(err)
	}
	// 400 plus 40 bytes of overhead, rounded up.
	if got := binary.LittleEndian.Uint32(data); got != 448 {
		t.Errorf("automatic stack size = %d, want 448", got)
	}
}
