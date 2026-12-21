package main

import (
	"os"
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
// and src/runtime/runtime-gdb.py. Maps print differently in each debugger.
var debuggerChecks = []struct{ name, value, lldb, gdb string }{
	{name: "gStr", value: `"hello"`},
	{name: "gSl", value: `len=3 cap=3`},
	{name: "gAny", value: `\(int\) 42`},
	{name: "gNil", value: `nil`},
	{name: "gErr", value: `\(\*errors\.errorString\) 0x[0-9a-f]+`},
	{name: "gP", value: `.*x = 3, y = 4`},
	{name: "gPP", value: `\(\*\*main\.point\) 0x[0-9a-f]+`},
	{name: "gMap",
		lldb: `0x[0-9a-f]+ len=3 \{("[abc]": [123](, )?){3}\}`,
		gdb:  `len=3 = \{(\["[abc]"\] = [123](, )?){3}\}`},
	{name: "gMapP",
		lldb: `0x[0-9a-f]+ len=1 \{7: \(x = 1, y = 2\)\}`,
		gdb:  `len=1 = \{\[7\] = \{x = 1, y = 2\}\}`},
	{name: "gMapB",
		lldb: `0x[0-9a-f]+ len=1 \{"big": \{ \[0\] = 9 \[1\] = 0 `,
		gdb:  `len=1 = \{\["big"\] = \{9, 0 <repeats 39 times>\}\}`},
	{name: "gMapI",
		lldb: `0x[0-9a-f]+ len=1 \{"x": \(int\) 5\}`,
		gdb:  `len=1 = \{\["x"\] = \(int\) 5\}`},
	{name: "gMapN", lldb: `NULL`, gdb: `nil`},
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
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("breakpoint on main.stop does not resolve on the macOS CI runner")
	}
	binary := buildDebuggerTest(t)
	script := filepath.Join(goenv.Get("TINYGOROOT"), "src", "runtime", "runtime_lldb.py")
	cmd := exec.Command(lldb, "-b",
		"-O", "command script import "+lldbQuote(script),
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
		value := c.value
		if c.lldb != "" {
			value = c.lldb
		}
		checks = append(checks, `main\.`+c.name+` = `+value)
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
		value := c.value
		if c.gdb != "" {
			value = c.gdb
		}
		checks = append(checks, `(?m)^\$`+strconv.Itoa(i+1)+` = `+value)
	}
	output, err := exec.Command(gdb, append(args, binary)...).CombinedOutput()
	if err != nil {
		t.Fatalf("gdb failed: %v\n%s", err, output)
	}
	checkDebuggerOutput(t, string(output), checks)
}

func TestDebuggerArgs(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("debugger tests run on darwin and linux")
	}
	for _, tc := range []struct {
		debugger string
		args     []string
	}{
		{"lldb", []string{"-b", "-o", "breakpoint set -n main.stop", "-o", "run", "-o", `target variable -r ^main\.gStr$`, "-o", "bt 2"}},
		{"gdb", []string{"-nx", "-batch", "-ex", "break main.stop", "-ex", "run", "-ex", "print 'main.gStr'", "-ex", "bt 2"}},
	} {
		t.Run(tc.debugger, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(tc.debugger); err != nil {
				t.Skip(tc.debugger + " not found")
			}
			if tc.debugger == "gdb" && runtime.GOOS != "linux" {
				t.Skip("gdb test runs on linux")
			}
			if tc.debugger == "lldb" && runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
				t.Skip("breakpoint on main.stop does not resolve on the macOS CI runner")
			}
			args := append([]string{"test-main", tc.debugger, "-opt=0", "testdata/debugger.go", "--"}, tc.args...)
			output, err := exec.Command(os.Args[0], args...).CombinedOutput()
			if err != nil {
				t.Fatalf("tinygo %s failed: %v\n%s", tc.debugger, err, output)
			}
			checkDebuggerOutput(t, string(output), []string{
				`main\.stop ?\(\) at \S*debugger\.go`,
				`main\.main ?\(\) at \S*debugger\.go`,
				`"hello"`,
			})
		})
	}
}
