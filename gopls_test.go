package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

func tinygoCommand(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"test-main"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TINYGOROOT="+goenv.Get("TINYGOROOT"), "GOFLAGS=")
	return cmd
}

func TestEnvTarget(t *testing.T) {
	for _, tc := range []struct{ target, tag string }{
		{"pico", "rp2040"},
		{"microbit", "tinygo.pow10"}, // the merged GOROOT depends on the Go version
	} {
		t.Run(tc.target, func(t *testing.T) {
			out, err := tinygoCommand(t, ".", "env", "-target="+tc.target, "-json").CombinedOutput()
			if err != nil {
				t.Fatalf("%v:\n%s", err, out)
			}
			var env map[string]string
			if err := json.Unmarshal(out, &env); err != nil {
				t.Fatalf("%v:\n%s", err, out)
			}
			if env["GOARCH"] != "arm" {
				t.Errorf("GOARCH = %q, want arm", env["GOARCH"])
			}
			if !strings.Contains(env["GOFLAGS"], tc.tag) || strings.Contains(env["GOFLAGS"], "go1.") {
				t.Errorf("unexpected GOFLAGS %q", env["GOFLAGS"])
			}
			if _, err := os.Stat(filepath.Join(env["GOROOT"], "src", "machine")); err != nil {
				t.Errorf("GOROOT has no machine package: %v", err)
			}
		})
	}
}

func TestGopls(t *testing.T) {
	if _, err := findGopls(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	src := "package main\n\nimport \"machine\"\n\nfunc main() {\n\tmachine.LED.High()\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		errors bool
	}{
		{"pico", false},
		{"wasip1", true},
	} {
		out, err := tinygoCommand(t, dir, "gopls", "-target="+tc.target, "check", "main.go").CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v:\n%s", tc.target, err, out)
		}
		if got := strings.Contains(string(out), "undefined: machine.LED"); got != tc.errors {
			t.Errorf("%s: unexpected output:\n%s", tc.target, out)
		}
	}
}
