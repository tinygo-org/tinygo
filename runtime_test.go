package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/goenv"
)

// TestTimerStopResetRace checks that stopping or resetting a timer while its
// callback is running behaves correctly. It reaches into the runtime timer
// hooks via //go:linkname and relies on the threads scheduler, which is only
// used on these hosts.
func TestTimerStopResetRace(t *testing.T) {
	t.Parallel()

	switch runtime.GOOS {
	case "darwin", "linux":
	default:
		t.Skipf("host GOOS %s does not use the threads scheduler", runtime.GOOS)
	}
	runTest("timer_stop_reset_race.go", optionsFromTarget("", sema), t, nil, nil)
}

// TestGoroutineStartUnderGC checks that the GC can stop threads that are
// starting a goroutine.
func TestGoroutineStartUnderGC(t *testing.T) {
	t.Parallel()

	switch runtime.GOOS {
	case "darwin", "linux":
	default:
		t.Skipf("host GOOS %s does not use the threads scheduler", runtime.GOOS)
	}
	runTest("goroutine_start_under_gc.go", optionsFromTarget("", sema), t, nil, nil)
}

// TestTimerStress runs timer and sleep stress programs. Timers fire while other
// goroutines stop, reset and create timers, sleep, and the GC runs. It covers
// the threads and tasks schedulers on the host, and the cores scheduler on
// riscv-qemu when qemu is installed. Programs that hold a timer callback in
// flight need a second core to keep running, so only the cores scheduler runs
// them.
func TestTimerStress(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipping timer stress tests in short mode")
	}
	programs := []string{
		"timer_queue_growth.go",
		"timer_concurrent_growth.go",
		"timer_stop_reset_stress.go",
		"timer_ticker_gc.go",
		"timer_growth_under_gc.go",
		"sleepers.go",
	}
	coresPrograms := []string{
		"timer_stop_reset_race.go",
		"timer_reserve_alloc.go",
		"timer_reserve_alloc_multicore.go",
		"timer_shared_growth.go",
	}
	type config struct {
		name      string
		target    string
		scheduler string
	}
	var configs []config
	switch runtime.GOOS {
	case "darwin", "linux":
		configs = append(configs, config{"threads", "", "threads"}, config{"tasks", "", "tasks"})
	}
	if _, err := exec.LookPath("qemu-system-riscv32"); err == nil {
		configs = append(configs, config{"riscv-qemu", "riscv-qemu", ""})
	}
	if len(configs) == 0 {
		t.Skip("no supported scheduler configuration on this host")
	}
	for _, c := range configs {
		cfgPrograms := programs
		if c.target == "riscv-qemu" {
			cfgPrograms = append(slices.Clip(cfgPrograms), coresPrograms...)
		}
		for _, program := range cfgPrograms {
			t.Run(c.name+"/"+program, func(t *testing.T) {
				t.Parallel()
				options := optionsFromTarget(c.target, sema)
				options.Scheduler = c.scheduler
				if c.target == "riscv-qemu" && program == "timer_stop_reset_stress.go" {
					// Short length still takes over 2 minutes on assert builds in CI.
					options.GlobalValues = map[string]map[string]string{"main": {"size": "small"}}
				}
				runTest(program, options, t, nil, nil)
			})
		}
	}
}

func TestGoexitCrash(t *testing.T) {
	t.Parallel()

	program := buildProgram(t, "testdata/goexit.go", optionsFromTarget("", sema))
	for _, tc := range []struct {
		name string
		want string
	}{
		{"main", "fatal error: all goroutines are asleep - deadlock!"},
		{"deadlock", "fatal error: all goroutines are asleep - deadlock!"},
		{"exit", "fatal error: all goroutines are asleep - deadlock!"},
		{"main-other", "fatal error: all goroutines are asleep - deadlock!"},
		{"in-panic", "fatal error: all goroutines are asleep - deadlock!"},
		{"panic", "panic: panic after Goexit"},
		{"recovered-panic", "fatal error: all goroutines are asleep - deadlock!"},
		{"recover-before-panic", "fatal error: all goroutines are asleep - deadlock!"},
		{"recover-before-panic-loop", "fatal error: all goroutines are asleep - deadlock!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			output, err := exec.CommandContext(ctx, program, tc.name).CombinedOutput()
			if err == nil {
				t.Fatal("program unexpectedly exited successfully")
			}
			if !strings.Contains(string(output), tc.want) {
				t.Fatalf("output does not contain %q:\n%s", tc.want, output)
			}
		})
	}

	for _, tc := range []struct {
		name          string
		arg           string
		panicStrategy string
		want          string
	}{
		{"wasip1-deadlock", "deadlock", "", "fatal error: all goroutines are asleep - deadlock!"},
		{"wasip1-goexit-panic-trap", "defer", "trap", "defer ran"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := optionsFromTarget("wasip1", sema)
			options.PanicStrategy = tc.panicStrategy
			program := buildProgram(t, "testdata/goexit.go", options)
			data, err := os.ReadFile(program)
			if err != nil {
				t.Fatal("failed to read binary:", err)
			}

			output := &bytes.Buffer{}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter())
			defer r.Close(ctx)
			wasi_snapshot_preview1.MustInstantiate(ctx, r)
			moduleConfig := wazero.NewModuleConfig().
				WithArgs(program, tc.arg).
				WithStdout(output).
				WithStderr(output)
			_, err = r.InstantiateWithConfig(ctx, data, moduleConfig)
			if err == nil {
				t.Fatal("program unexpectedly exited successfully")
			}
			if !strings.Contains(output.String(), tc.want) {
				t.Fatalf("output does not contain %q:\n%s", tc.want, output.String())
			}
		})
	}
}

func TestRuntimeFatal(t *testing.T) {
	t.Parallel()

	options := optionsFromTarget("", sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}

	output := &bytes.Buffer{}
	_, err = buildAndRun("testdata/runtimefatal.go", config, output, nil, nil, time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
		cmd.Stdout = nil
		cmd.Stderr = nil
		data, err := cmd.CombinedOutput()
		output.Write(data)
		return err
	})
	if err == nil {
		t.Fatal("program unexpectedly exited successfully")
	}
	if want := "fatal error: sync: unlock of unlocked Mutex"; !strings.Contains(output.String(), want) {
		t.Fatalf("output does not contain %q:\n%s", want, output.String())
	}
	if strings.Contains(output.String(), "recovered:") {
		t.Fatalf("fatal runtime error was recovered:\n%s", output.String())
	}
}

// Test that a memory fault through an unsafe.Pointer does not hang. It is
// recovered in a called function, and crashes in the deferring function itself.
func TestUnsafeFault(t *testing.T) {
	t.Parallel()

	options := optionsFromTarget("", sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		output := &bytes.Buffer{}
		_, err := buildAndRun("testdata/unsafefault.go", config, output, args, nil, time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
			cmd.Stdout = nil
			cmd.Stderr = nil
			data, err := cmd.CombinedOutput()
			output.Write(data)
			return err
		})
		return output.String(), err
	}

	output, err := run()
	if err != nil || !strings.Contains(output, "recovered: true") {
		t.Errorf("fault in a call was not recovered: %v\n%s", err, output)
	}
	output, err = run("crash")
	if err == nil || !strings.Contains(output, "panic: ") {
		t.Errorf("fault without a call did not crash with a message: %v\n%s", err, output)
	}
}

// Test that SIGPIPE is handled as in Go. The child inherits SIGPIPE ignored
// and writes to a pipe without a reader.
func TestSigpipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SIGPIPE on Windows")
	}
	t.Parallel()

	program := buildProgram(t, "testdata/sigpipe.go", optionsFromTarget("", sema))
	for _, tc := range []struct {
		name   string
		state  string
		stderr string
	}{
		{"stdout", "signal: broken pipe", ""},
		{"println", "signal: broken pipe", ""},
		{"stdout-replaced", "signal: broken pipe", ""},
		{"stdout-is-pipe", "exit status 0", "EPIPE\nstill running\n"},
		{"notify", "exit status 0", "EPIPE\nstill running\n"},
		{"reset", "exit status 0", "EPIPE\nstill running\n"},
		// SIGPIPE is caught, not ignored, even when inherited as ignored.
		{"mask", "exit status 0", "SigIgn false\nSigCgt true\nstill running\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "mask" && runtime.GOOS != "linux" {
				t.Skip("reads /proc/self/status")
			}
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			r.Close()
			defer w.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			stderr := &bytes.Buffer{}
			sh := exec.CommandContext(ctx, "sh", "-c", `trap "" PIPE; exec "$0" "$1"`, program, tc.name)
			sh.Stdout = w
			sh.Stderr = stderr
			err = sh.Run()
			if sh.ProcessState == nil {
				t.Fatal(err)
			}
			if state := sh.ProcessState.String(); state != tc.state {
				t.Errorf("got %s, want %s", state, tc.state)
			}
			if stderr.String() != tc.stderr {
				t.Errorf("got stderr %q, want %q", stderr.String(), tc.stderr)
			}
		})
	}
}

// Test that the program can read stdin when the caller supplies it. The qemu
// targets run when their emulator is installed.
func TestStdin(t *testing.T) {
	t.Parallel()

	targets := []string{""}
	for _, target := range []struct{ name, emulator string }{
		{"cortex-m-qemu", "qemu-system-arm"},
		{"riscv-qemu", "qemu-system-riscv32"},
	} {
		if _, err := exec.LookPath(target.emulator); err == nil {
			targets = append(targets, target.name)
		}
	}

	for _, target := range targets {
		name := target
		if name == "" {
			name = "host"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			options := optionsFromTarget(target, sema)
			config, err := builder.NewConfig(&options)
			if err != nil {
				t.Fatal(err)
			}

			output := &bytes.Buffer{}
			_, err = buildAndRun(TESTDATA+"/stdin.go", config, output, nil, nil, time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
				cmd.Stdin = strings.NewReader("hello\nworld\nexit\n")
				return cmd.Run()
			})
			if err != nil {
				t.Error("failed to run:", err)
			}
			checkOutput(t, TESTDATA+"/stdin.txt", output.Bytes())
		})
	}
}

func TestRuntimeGOROOT(t *testing.T) {
	t.Parallel()

	program := buildProgram(t, "testdata/runtimegoroot.go", optionsFromTarget("", sema))
	for _, test := range []struct {
		name        string
		environment []string
		want        string
	}{
		{"startup environment", []string{"GOROOT=/startup"}, "/startup"},
		{"empty startup environment", []string{"GOROOT="}, goenv.Get("GOROOT")},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := runHostProgram(t, program, test.environment)
			want := test.want + "\n" + test.want + "\n"
			if output != want {
				t.Fatalf("unexpected output:\n%s\nwant:\n%s", output, want)
			}
		})
	}
}

func TestRuntimeGODEBUG(t *testing.T) {
	t.Parallel()

	hook := buildProgram(t, "testdata/runtimegodebug.go", optionsFromTarget("", sema))
	setting := buildProgram(t, "testdata/runtimegodebugsetting.go", optionsFromTarget("", sema))
	for _, test := range []struct {
		name        string
		program     string
		environment []string
		want        string
	}{
		{"compiled default", hook, nil, "true \"\"\ntrue \"\"\ntrue \"\"\ntrue \"tarinsecurepath=1\"\ntrue \"\"\ntrue \"\"\n"},
		{"environment override", hook, []string{"GODEBUG=tarinsecurepath=1"}, "true \"tarinsecurepath=1\"\ntrue \"\"\ntrue \"\"\ntrue \"tarinsecurepath=1\"\ntrue \"\"\ntrue \"\"\n"},
		{"setting compiled default", setting, nil, "true\nfalse\ntrue\ntrue\n"},
		{"setting environment override", setting, []string{"GODEBUG=tarinsecurepath=1"}, "false\nfalse\ntrue\ntrue\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := runHostProgram(t, test.program, test.environment)
			if output != test.want {
				t.Fatalf("unexpected output:\n%s\nwant:\n%s", output, test.want)
			}
		})
	}
}

func TestTimerChannelGC(t *testing.T) {
	t.Parallel()
	switch runtime.GOOS {
	case "darwin", "linux":
	default:
		t.Skipf("host GOOS %s does not use the Boehm GC", runtime.GOOS)
	}
	options := optionsFromTarget("", sema)
	// Enumeration must not race runtime allocations.
	// BDWGC is built without GC_THREADS in builder/bdwgc.go.
	options.Scheduler = "tasks"
	runTest("timer_gc.go", options, t, nil, nil)
}

func runHostProgram(t *testing.T, program string, environment []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	cmd.Env = environment
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}
