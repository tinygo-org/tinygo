package main

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/goenv"
)

// The regexes match output of the formatters in src/runtime/runtime_lldb.py
// and src/runtime/runtime-gdb.py.
var debuggerChecks = []struct{ name, value string }{
	{"gStr", `"hello"`},
	{"gSl", `len=3 cap=3`},
	{"gAny", `\(int\) 42`},
	{"gNil", `nil`},
	{"gErr", `\(\*errors\.errorString\) 0x[0-9a-f]+`},
	{"gP", `.*x = 3, y = 4`},
}

func buildDebuggerTest(t *testing.T) string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("debugger tests run on darwin and linux")
	}
	options := optionsFromTarget("", sema)
	options.Opt = "0"
	options.DSYM = runtime.GOOS == "darwin"
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "debugger")
	if err := Build("testdata/debugger.go", out, config); err != nil {
		t.Fatal(err)
	}
	return out
}

func checkDebuggerOutput(t *testing.T, output string, checks []string) {
	t.Helper()
	if strings.Contains(output, "Traceback") || strings.Contains(output, "Python Exception") {
		t.Errorf("formatter script raised an exception:\n%s", output)
	}
	for _, check := range checks {
		if !regexp.MustCompile(check).MatchString(output) {
			t.Errorf("output does not match %q:\n%s", check, output)
		}
	}
}

func TestLLDBFormatters(t *testing.T) {
	t.Parallel()
	lldb, err := exec.LookPath("lldb")
	if err != nil {
		t.Skip("lldb not found")
	}
	binary := buildDebuggerTest(t)
	script := filepath.Join(goenv.Get("TINYGOROOT"), "src", "runtime", "runtime_lldb.py")
	cmd := exec.Command(lldb, "-b",
		"-O", "command script import "+script,
		"-o", "breakpoint set -n main.stop",
		"-o", "run",
		"-o", "target variable -r ^main\\.g",
		"-o", "bt 2",
		binary)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("lldb failed: %v\n%s", err, output)
	}
	checks := []string{`main\.stop\(\) at debugger\.go`, `main\.main\(\) at debugger\.go`}
	for _, c := range debuggerChecks {
		checks = append(checks, `main\.`+c.name+` = `+c.value)
	}
	checkDebuggerOutput(t, string(output), checks)
}

func TestGDBFormatters(t *testing.T) {
	t.Parallel()
	gdb, err := exec.LookPath("gdb")
	if err != nil {
		t.Skip("gdb not found")
	}
	if runtime.GOOS != "linux" {
		t.Skip("gdb test runs on linux")
	}
	binary := buildDebuggerTest(t)
	script := filepath.Join(goenv.Get("TINYGOROOT"), "src", "runtime", "runtime-gdb.py")
	args := []string{"-nx", "-batch", "-ex", "source " + script, "-ex", "break main.stop", "-ex", "run"}
	var checks []string
	for i, c := range debuggerChecks {
		args = append(args, "-ex", "print 'main."+c.name+"'")
		checks = append(checks, `(?m)^\$`+strconv.Itoa(i+1)+` = `+c.value)
	}
	output, err := exec.Command(gdb, append(args, binary)...).CombinedOutput()
	if err != nil {
		t.Fatalf("gdb failed: %v\n%s", err, output)
	}
	checkDebuggerOutput(t, string(output), checks)
}
