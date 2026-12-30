package builder

import (
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/compileopts"
)

func TestExtraFilePathsTrimPath(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "tinygo")
	targetDir := filepath.Join(base, "workspace", "board", "myboard")

	wantRel := filepath.Join(root, "targets", "cortex-m-qemu.s")
	abs, trim := extraFilePaths(root, targetDir, "targets/cortex-m-qemu.s")
	if abs != wantRel || trim != "github.com/tinygo-org/tinygo/targets/cortex-m-qemu.s" {
		t.Fatalf("relative got (%q, %q), want (%q, github.com/tinygo-org/tinygo/targets/cortex-m-qemu.s)", abs, trim, wantRel)
	}

	inTarget := filepath.Join(targetDir, "start.s")
	abs, trim = extraFilePaths(root, targetDir, inTarget)
	if abs != inTarget || trim != "target/start.s" {
		t.Fatalf("in-targetDir got (%q, %q), want (%q, target/start.s)", abs, trim, inTarget)
	}

	external := filepath.Join(base, "workspace", "soc", "cm33", "vectors.s")
	abs, trim = extraFilePaths(root, targetDir, external)
	if abs != external || !strings.HasPrefix(trim, "external/") || !strings.HasSuffix(trim, "/vectors.s") {
		t.Fatalf("external got (%q, %q), want (%q, external/.../vectors.s)", abs, trim, external)
	}
}

func TestNewConfigAllowsSchedulerCoresOnBaremetalCortexM(t *testing.T) {
	targetFile := filepath.Join(t.TempDir(), "cm33.json")
	if err := os.WriteFile(targetFile, []byte(`{"inherits":["cortex-m33"],"build-tags":["platformhooks"],"scheduler":"cores"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewConfig(&compileopts.Options{
		Target:    targetFile,
		Semaphore: sema,
	})
	if err != nil {
		t.Fatalf("expected scheduler=cores to be allowed with platformhooks, got: %v", err)
	}
	if cfg.Scheduler() != "cores" {
		t.Fatalf("Scheduler() = %q, want cores", cfg.Scheduler())
	}
}

func TestPlatformHooksIntegrationFixture(t *testing.T) {
	appDir, err := filepath.Abs("../testdata/platformhooks/app")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("llvm_ir_opt0", func(t *testing.T) {
		options := &compileopts.Options{
			Target:        "pkg:example.com/platformhooks/board/testboard",
			Directory:     appDir,
			Opt:           "0",
			InterpTimeout: 180 * time.Second,
			Semaphore:     sema,
		}
		config, err := NewConfig(options)
		if err != nil {
			t.Fatal(err)
		}
		outIR := filepath.Join(t.TempDir(), "app.ll")
		if _, err := Build(".", outIR, t.TempDir(), config); err != nil {
			t.Fatal(err)
		}
		irBytes, err := os.ReadFile(outIR)
		if err != nil {
			t.Fatal(err)
		}
		ir := string(irBytes)

		runBody := findLLVMFunc(t, ir, "@runtime.run(")
		idxInit0 := strings.Index(runBody, "@runtime.platformInit0")
		idxRand := strings.Index(runBody, "@runtime.initRand")
		idxHeap := strings.Index(runBody, "@runtime.initHeap")
		if idxInit0 < 0 || idxRand < 0 || idxHeap < 0 || !(idxInit0 < idxRand && idxRand < idxHeap) {
			t.Fatalf("unexpected boot order in runtime.run: init0=%d rand=%d heap=%d", idxInit0, idxRand, idxHeap)
		}

		if !strings.Contains(ir, "@runtime.platformInit1") || !strings.Contains(ir, "@runtime.initAll") {
			t.Fatal("missing @runtime.platformInit1 or @runtime.initAll in LLVM IR")
		}

		putcharBody := findLLVMFunc(t, ir, "@runtime.putchar(")
		if !strings.Contains(putcharBody, "consoleReady") {
			t.Fatalf("expected consoleReady reference in runtime.putchar, got:\n%s", putcharBody)
		}
		if !strings.Contains(putcharBody, "load volatile i32") {
			if !strings.Contains(putcharBody, "(*runtime/volatile.Register32).Get") {
				t.Fatalf("expected volatile load of consoleReady in runtime.putchar, got:\n%s", putcharBody)
			}
			loadBody := findLLVMFunc(t, ir, "runtime/volatile.LoadUint32")
			if !strings.Contains(loadBody, "load volatile i32") {
				t.Fatalf("expected load volatile i32 in runtime/volatile.LoadUint32, got:\n%s", loadBody)
			}
		}
	})

	t.Run("linked_elf_optz", func(t *testing.T) {
		options := &compileopts.Options{
			Target:        "pkg:example.com/platformhooks/board/testboard",
			Directory:     appDir,
			Opt:           "z",
			Debug:         true,
			InterpTimeout: 180 * time.Second,
			Semaphore:     sema,
		}
		config, err := NewConfig(options)
		if err != nil {
			t.Fatal(err)
		}
		outELF := filepath.Join(t.TempDir(), "app.elf")
		res, err := Build(".", outELF, t.TempDir(), config)
		if err != nil {
			t.Fatal(err)
		}
		f, err := elf.Open(res.Executable)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if f.Entry == 0 {
			t.Fatal("ELF entry point is 0")
		}
		if f.Section(".text") == nil {
			t.Fatal("missing .text section in linked ELF")
		}
	})
}

func findLLVMFunc(t *testing.T, ir, sym string) string {
	t.Helper()
	for line := range strings.SplitSeq(ir, "\n") {
		if strings.HasPrefix(line, "define ") && strings.Contains(line, sym) {
			start := strings.Index(ir, line)
			body := ir[start:]
			if end := strings.Index(body, "\n}"); end > 0 {
				return body[:end]
			}
			return body
		}
	}
	t.Fatalf("missing definition for %s in LLVM IR", sym)
	return ""
}
