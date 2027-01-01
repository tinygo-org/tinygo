package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

func TestBuildCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(wantErr string, args ...string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"test-main", "build", "-check", "-target=wasip1"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TINYGOROOT="+goenv.Get("TINYGOROOT"), "GOWORK=off", "GOFLAGS=")
		output, err := cmd.CombinedOutput()
		if (err != nil) != (wantErr != "") || !strings.Contains(string(output), wantErr) {
			t.Fatalf("build -check %v: got %v, want %q\n%s", args, err, wantErr, output)
		}
	}

	write("go.mod", "module example.com/probe\n\ngo 1.25\n")
	write("main.go", "package main\nfunc main() {}\n")
	check("")
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatalf("unexpected files after -check: %v, %v", files, err)
	}
	check("cannot use -check with -o", "-o", "out.wasm")
	write("bad.go", "//go:build tinygo && wasip1\n\npackage main\nvar _ = missingSymbol\n")
	check("undefined: missingSymbol")
}
