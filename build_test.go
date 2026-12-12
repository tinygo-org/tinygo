package main

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/diagnostics"
	"github.com/tinygo-org/tinygo/goenv"
	"tinygo.org/x/go-llvm"
)

func TestReflectMethodReferences(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		declaration string
		call        string
	}{
		{"expression", "var lookup = reflect.Type.MethodByName", `lookup(reflect.TypeOf(target{}), "Kept")`},
		{"bound", "var lookup = reflect.TypeOf(target{}).MethodByName", `lookup("Kept")`},
		{"interface", `func lookup(t interface{ MethodByName(string) (reflect.Method, bool) }) (reflect.Method, bool) {
			return t.MethodByName("Kept")
		}`, `lookup(reflect.TypeOf(target{}))`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `package main
import "reflect"
type target struct{}
func (target) Kept() {}
` + tc.declaration + `
func main() {
	method, ok := ` + tc.call + `
	if !ok || method.Name != "Kept" {
		panic("indirect method lookup lost metadata")
	}
}`
			path := filepath.Join(t.TempDir(), "main.go")
			if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			options := optionsFromTarget("", sema)
			config, err := builder.NewConfig(&options)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			_, err = buildAndRun(path, config, &output, nil, nil, 2*time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
				return cmd.Run()
			})
			if err != nil {
				t.Fatalf("indirect method lookup failed: %v\n%s", err, output.String())
			}
		})
	}
}

func TestReflectMethodExpressionRetention(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("symbol check requires an ELF binary")
	}
	source := `package main

import "reflect"

type target struct{}

func (target) Keep()  {}
func (target) Other() {}

func unusedMethodExpression() func(reflect.Value, string) reflect.Value {
	return reflect.Value.MethodByName
}

func main() {
	if !reflect.ValueOf(target{}).MethodByName("Keep").IsValid() {
		panic("method lookup lost metadata")
	}
}`
	path := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	options := optionsFromTarget("", sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	symbols := make(map[string]bool)
	var output bytes.Buffer
	_, err = buildAndRun(path, config, &output, nil, nil, 2*time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
		if err := cmd.Run(); err != nil {
			return err
		}
		file, err := elf.Open(result.Executable)
		if err != nil {
			return err
		}
		defer file.Close()
		elfSymbols, err := file.Symbols()
		if err != nil {
			return err
		}
		for _, symbol := range elfSymbols {
			symbols[symbol.Name] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("method expression retention test failed: %v\n%s", err, output.String())
	}
	if !symbols["(main.target).Keep"] {
		t.Error("constant method lookup did not retain Keep")
	}
	if symbols["(main.target).Other"] {
		t.Error("unused method expression retained unrelated method Other")
	}
}

func TestReflectMakeFuncReachability(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, source string
	}{
		{"function value", `
var makeCallback = reflect.MakeFunc

func main() {
	f := makeCallback(reflect.TypeFor[func(int) int](), func(args []reflect.Value) []reflect.Value {
		return args
	}).Interface().(func(int) int)
	if f(42) != 42 {
		panic("wrong callback result")
	}
}`},
		{"Seq", `
func values(yield func(int) bool) {
	yield(42)
}

func main() {
	var got int64
	for value := range reflect.ValueOf(values).Seq() {
		got += value.Int()
	}
	if got != 42 {
		panic("wrong sequence result")
	}
}`},
		{"Seq2", `
func pairs(yield func(int, int) bool) {
	yield(1, 42)
}

func main() {
	var key, value int64
	for k, v := range reflect.ValueOf(pairs).Seq2() {
		key, value = k.Int(), v.Int()
	}
	if key != 1 || value != 42 {
		panic("wrong sequence pair")
	}
}`},
		{"dead indirect ABI boxing", `
import "os"

type method interface{ Value() int }
type first int
type second int
type dead struct{}

func (v first) Value() int  { return int(v) }
func (v second) Value() int { return int(v) + 1 }
func (dead) Value() int {
	f := reflect.MakeFunc(reflect.TypeFor[func() int](), func([]reflect.Value) []reflect.Value {
		return []reflect.Value{reflect.ValueOf(7)}
	}).Interface().(func() int)
	return f()
}

var sink method

//go:noinline
func deadBox() [16384]byte {
	sink = dead{}
	return [16384]byte{}
}

func main() {
	n := len(os.Args)
	want := n
	if n > 1 {
		sink = first(n)
	} else {
		sink = second(n)
		want++
	}
	if sink.Value() != want {
		panic("wrong interface dispatch result")
	}
}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.go")
			if err := os.WriteFile(path, []byte("package main\nimport \"reflect\"\n"+tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			options := optionsFromTarget("", sema)
			config, err := builder.NewConfig(&options)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			_, err = buildAndRun(path, config, &output, nil, nil, 2*time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
				return cmd.Run()
			})
			if err != nil {
				t.Fatalf("reflected program failed: %v\n%s", err, output.String())
			}
		})
	}
}

func TestEscapeAnalysisAtOptZero(t *testing.T) {
	t.Parallel()

	for _, opt := range []string{"0", "1"} {
		t.Run(opt, func(t *testing.T) {
			t.Parallel()

			options := optionsFromTarget("", sema)
			options.Opt = opt
			config, err := builder.NewConfig(&options)
			if err != nil {
				t.Fatal(err)
			}

			out := filepath.Join(t.TempDir(), "out")
			if err := Build("testdata/escape-noheap.go", out, config); err != nil {
				t.Fatalf("build at -opt=%s failed: %v", opt, err)
			}
		})
	}
}

func TestBuild(t *testing.T) {
	t.Parallel()

	tests := []string{
		"aggregatestorage.go",
		"alias.go",
		"atomic.go",
		"binop.go",
		"calls.go",
		"cgo/",
		"channel.go",
		"chanrecover.go",
		"clearloop.go",
		"coreassign.go",
		"coreswake.go",
		"embed/",
		"emptystring.go",
		"finalizer.go",
		"finalizerbits.go",
		"finalizeridle.go",
		"finalizerinvariants.go",
		"finalizerlarge.go",
		"float.go",
		"gc-register-root.go",
		"gc-saved-register.go",
		"gc.go",
		"gcstacks.go",
		"generics.go",
		"go1.21.go",
		"go1.22/",
		"go1.23/",
		"go1.27.go",
		"goroutine-waves.go",
		"goroutines.go",
		"init.go",
		"init_multi.go",
		"interface-blank.go",
		"interface.go",
		"makeslice.go",
		"json.go",
		"localtypes/",
		"localtypes.go",
		"map.go",
		"map_bigkey.go",
		"math.go",
		"mathbits.go",
		"oldgo/",
		"print.go",
		"promoted.go",
		"reflect.go",
		"reflect-method-values.go",
		"reflect-promoted-lookup.go",
		"signal.go",
		"signalnotify.go",
		"slice.go",
		"slicebounds.go",
		"slicegrow.go",
		"sort.go",
		"stdlib.go",
		"string.go",
		"stringfrombytes.go",
		"stringfrombytes_stress.go",
		"structs.go",
		"sync-contention.go",
		"testing.go",
		"timer_node_reuse_gc.go",
		"timers.go",
		"typealias.go",
		"typeassert-typeid.go",
		"zeroalloc.go",
	}

	if *testTarget != "" {
		// This makes it possible to run one specific test (instead of all),
		// which is especially useful to quickly check whether some changes
		// affect a particular target architecture.
		options := optionsFromTarget(*testTarget, sema)
		runPlatTests(options, tests, t)
		if *testTarget == "wasip1" {
			t.Run("cgo-realloc", func(t *testing.T) {
				runTest("cgo-realloc/", options, t, nil, nil)
			})
		}
		return
	}

	t.Run("Host", func(t *testing.T) {
		t.Parallel()
		hostOptions := optionsFromTarget("", sema)
		runPlatTests(hostOptions, tests, t)
		for _, name := range gcStackNativeTests {
			t.Run(name, func(t *testing.T) {
				if runtime.GOOS == "windows" && (name == "gcstacks-stale.go" || name == "gcstacks-sleepers.go" || name == "gcstacks-blocked.go") {
					t.Skip("boehm scans whole goroutine stacks with the tasks scheduler")
				}
				t.Parallel()
				runTest(name, hostOptions, t, nil, nil)
			})
		}
		for _, skipped := range gcStackNativeSkipped {
			t.Run(skipped.name, func(t *testing.T) {
				t.Skip(skipped.reason)
			})
		}
		t.Run("testing.go-verbose", func(t *testing.T) {
			t.Parallel()
			runTest("testing-verbose.go", hostOptions, t, nil, nil)
		})
		t.Run("testing-bench.go", func(t *testing.T) {
			t.Parallel()
			runTest("testing-bench.go", hostOptions, t, nil, nil)
		})

		// scheduler.threads needs threadID, which exists only on Linux and Darwin.
		// scheduler.none does not link on Windows.
		switch runtime.GOOS {
		case "darwin", "linux":
			t.Run("gcstacks-blocked.go-gc=boehm-scheduler=tasks", func(t *testing.T) {
				t.Parallel()
				options := compileopts.Options(hostOptions)
				options.GC = "boehm"
				options.Scheduler = "tasks"
				runTest("gcstacks-blocked.go", options, t, nil, nil)
			})
			for _, scheduler := range []string{"threads", "none"} {
				t.Run("finalizerinvariants.go-gc-conservative-scheduler-"+scheduler, func(t *testing.T) {
					t.Parallel()
					options := compileopts.Options(hostOptions)
					options.GC = "conservative"
					options.Scheduler = scheduler
					options.Tags = append(append([]string(nil), hostOptions.Tags...), "runtime_asserts")
					runTest("finalizerinvariants.go", options, t, nil, nil)
				})
			}
		}
	})

	t.Run("boehm-finalizers", func(t *testing.T) {
		t.Parallel()
		options := optionsFromTarget("wasm", sema)
		options.GC = "boehm"
		t.Run("finalizerlarge.go-graph", func(t *testing.T) {
			t.Parallel()
			testOptions := compileopts.Options(options)
			testOptions.GlobalValues = map[string]map[string]string{
				"main": {"finalizerLargeMode": "graph"},
			}
			runTest("finalizerlarge.go", testOptions, t, nil, nil)
		})
		for _, name := range []string{
			"finalizer.go",
			"finalizerbits.go",
			"finalizeridle.go",
			"finalizerlarge.go",
			"finalizerinvariants.go",
		} {
			name := name
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				testOptions := compileopts.Options(options)
				if name == "finalizerlarge.go" {
					testOptions.GlobalValues = map[string]map[string]string{
						"main": {"finalizerLargeMode": "runner-payload"},
					}
				}
				runTest(name, testOptions, t, nil, nil)
			})
		}
	})

	// Test a few build options.
	t.Run("build-options", func(t *testing.T) {
		t.Parallel()

		// Test with few optimizations enabled (no inlining, etc).
		t.Run("opt=1", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("", sema)
			opts.Opt = "1"
			runTestWithConfig("stdlib.go", t, opts, nil, nil)
		})

		// Test with only the bare minimum of optimizations enabled.
		// TODO: fix this for stdlib.go, which currently fails.
		t.Run("opt=0", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("", sema)
			opts.Opt = "0"
			runTestWithConfig("print.go", t, opts, nil, nil)
		})

		if !testing.Short() {
			t.Run("wasip1-multipart-scheduler=none-opt=2", func(t *testing.T) {
				t.Parallel()
				opts := optionsFromTarget("wasip1", sema)
				opts.Opt = "2"
				opts.GC = "precise"
				opts.Scheduler = "none"
				runTestWithConfig("wasi-multipart-noscheduler.go", t, opts, nil, nil)
			})
		}

		t.Run("opt=0-gc=boehm", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("", sema)
			opts.Opt = "0"
			opts.GC = "boehm"
			runTestWithConfig("gc-boehm-opt0.go", t, opts, nil, nil)
		})

		// Regression test: at -opt=0 the compiler does not always remove a
		// local escaping through a pointer cast, so printitf used to
		// allocate on the panic path. printitf is //go:noheap, so a
		// regression here makes the build fail with a linker error.
		t.Run("opt=0-printitf-cortex-m-qemu", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("cortex-m-qemu", sema)
			opts.Opt = "0"
			config, err := builder.NewConfig(&opts)
			if err != nil {
				t.Fatal(err)
			}
			err = Build("testdata/panic-value.go", t.TempDir()+"/panic-value", config)
			if err != nil {
				w := &bytes.Buffer{}
				diagnostics.CreateDiagnostics(err).WriteTo(w, "")
				t.Fatal(w.String())
			}
		})

		// Regression test: at -opt=0 the compiler does not always remove a
		// local escaping through Queue.Push, so runGC used to allocate while
		// marking the runqueue. runGC is //go:noheap, so a regression here
		// makes the build fail with a linker error instead of silently
		// hanging like it used to.
		t.Run("opt=0-gc-cortex-m-qemu", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("cortex-m-qemu", sema)
			opts.Opt = "0"
			emuCheck(t, opts)
			runTestWithConfig("gc.go", t, opts, nil, nil)
			runTestWithConfig("gc-register-root.go", t, opts, nil, nil)
		})

		// At -opt=0 the compiler keeps roots in callee-saved registers
		// across a call. The host only runs the block GC when asked for it.
		if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
			for _, gc := range []string{"conservative", "precise"} {
				t.Run("opt=0-scheduler=tasks-gc="+gc, func(t *testing.T) {
					t.Parallel()
					opts := optionsFromTarget("", sema)
					opts.Opt = "0"
					opts.GC = gc
					opts.Scheduler = "tasks"
					runTestWithConfig("gc-register-root.go", t, opts, nil, nil)
				})
			}
		}

		t.Run("gc=none-runtime-panic", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("cortex-m-qemu", sema)
			opts.GC = "none"
			opts.Scheduler = "none"
			config, err := builder.NewConfig(&opts)
			if err != nil {
				t.Fatal(err)
			}
			err = Build("testdata/trivialpanic.go", t.TempDir()+"/trivialpanic", config)
			if err != nil {
				w := &bytes.Buffer{}
				diagnostics.CreateDiagnostics(err).WriteTo(w, "")
				t.Fatal(w.String())
			}
		})

		t.Run("scheduler=none-uefi", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("uefi-amd64", sema)
			opts.Scheduler = "none"
			config, err := builder.NewConfig(&opts)
			if err != nil {
				t.Fatal(err)
			}
			err = Build("testdata/trivialpanic.go", t.TempDir()+"/trivialpanic", config)
			if err != nil {
				w := &bytes.Buffer{}
				diagnostics.CreateDiagnostics(err).WriteTo(w, "")
				t.Fatal(w.String())
			}
		})

		t.Run("ldflags", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("", sema)
			opts.GlobalValues = map[string]map[string]string{
				"main": {
					"someGlobal": "foobar",
				},
			}
			runTestWithConfig("ldflags.go", t, opts, nil, nil)
		})

		// Same as ldflags, but the global has a default value in source.
		// -ldflags -X must override it, matching standard Go behaviour.
		t.Run("ldflags-initialized", func(t *testing.T) {
			t.Parallel()
			opts := optionsFromTarget("", sema)
			opts.GlobalValues = map[string]map[string]string{
				"main": {
					"someGlobal": "foobar",
				},
			}
			runTestWithConfig("ldflags-initialized.go", t, opts, nil, nil)
		})
	})

	// Short mode skips the targets that every host can test. Linux CI tests
	// them without -short.
	if !testing.Short() {
		t.Run("EmulatedCortexM3", func(t *testing.T) {
			t.Parallel()
			runPlatTests(optionsFromTarget("cortex-m-qemu", sema), tests, t)
		})

		t.Run("EmulatedRISCV", func(t *testing.T) {
			t.Parallel()
			for _, scheduler := range []string{"cores", "tasks"} {
				t.Run(scheduler, func(t *testing.T) {
					t.Parallel()
					opts := optionsFromTarget("riscv-qemu", sema)
					opts.Scheduler = scheduler
					runPlatTests(opts, tests, t)
				})
			}
		})

		t.Run("AVR", func(t *testing.T) {
			t.Parallel()
			runPlatTests(optionsFromTarget("simavr", sema), tests, t)
			t.Run("avr-i2c.go", func(t *testing.T) {
				t.Parallel()
				runTest("avr-i2c.go", optionsFromTarget("arduino-uno", sema), t, nil, nil)
			})
		})

		t.Run("WebAssembly", func(t *testing.T) {
			t.Parallel()

			runPlatTests(optionsFromTarget("wasm", sema), tests, t)
			runGCLivenessTest(optionsFromTarget("wasm", sema), t)
			runGCStackTests(t, optionsFromTarget("wasm", sema))
			runWasmStackOverflowTests(t, optionsFromTarget("wasm", sema))
			t.Run("gcstacks-finalizer.go", func(t *testing.T) {
				t.Parallel()
				runTest("gcstacks-finalizer.go", optionsFromTarget("wasm", sema), t, nil, nil)
			})
			// Test with -gc=boehm.
			t.Run("gc.go-boehm", func(t *testing.T) {
				t.Parallel()
				optionsBoehm := optionsFromTarget("wasm", sema)
				optionsBoehm.GC = "boehm"
				runTest("gc.go", optionsBoehm, t, nil, nil)
				runTest("gc-boehm.go", optionsBoehm, t, nil, nil)
			})
		})
		t.Run("WASIp1", func(t *testing.T) {
			t.Parallel()
			options := optionsFromTarget("wasip1", sema)
			runPlatTests(options, tests, t)
			runGCLivenessTest(options, t)
			runGCStackTests(t, options)
			runGCStackSizeTests(t, options)
			runWasmStackOverflowTests(t, options)
			t.Run("gcstacks-finalizer.go", func(t *testing.T) {
				t.Skip("finalizers only run deterministically on the wasm target")
			})
			t.Run("cgo-realloc", func(t *testing.T) {
				runTest("cgo-realloc/", options, t, nil, nil)
			})

			// Test that -gc=leaking reuses the stacks of exited goroutines.
			t.Run("goroutines-leaking", func(t *testing.T) {
				t.Parallel()
				optionsLeaking := optionsFromTarget("wasip1", sema)
				optionsLeaking.GC = "leaking"
				runTest("goroutines-leaking.go", optionsLeaking, t, nil, nil)
			})

			// Test with -gc=boehm.
			t.Run("gc.go-boehm", func(t *testing.T) {
				t.Parallel()
				optionsBoehm := optionsFromTarget("wasip1", sema)
				optionsBoehm.GC = "boehm"
				runTest("gc.go", optionsBoehm, t, nil, nil)
				runTest("gc-boehm.go", optionsBoehm, t, nil, nil)
			})
		})
		t.Run("WASIp2", func(t *testing.T) {
			t.Parallel()
			runPlatTests(optionsFromTarget("wasip2", sema), tests, t)
			runGCLivenessTest(optionsFromTarget("wasip2", sema), t)
			runGCStackTests(t, optionsFromTarget("wasip2", sema))
			runWasmStackOverflowTests(t, optionsFromTarget("wasip2", sema))
		})
		t.Run("WASIp3", func(t *testing.T) {
			if llvm.VersionMajor < 23 {
				t.Skipf("wasip3 requires LLVM 23 or newer, have %s", llvm.Version)
			}
			t.Parallel()
			runPlatTests(optionsFromTarget("wasip3", sema), tests, t)
			runGCLivenessTest(optionsFromTarget("wasip3", sema), t)
			runGCStackTests(t, optionsFromTarget("wasip3", sema))
		})
	}

	// Linux CI also tests the other Linux architectures without -short, so
	// short mode skips them. Windows CI runs only in short mode, so
	// Windows386 continues to run.
	if runtime.GOOS == "linux" && !testing.Short() {
		for name, osArch := range supportedLinuxArches {
			options := optionsFromOSARCH(osArch, sema)
			if options.GOARCH != runtime.GOARCH { // Native architecture already run above.
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					runPlatTests(options, tests, t)
				})
			}
		}
		t.Run("MIPS little-endian", func(t *testing.T) {
			// Run a single test for GOARCH=mipsle to see whether it works at
			// all. It is already mostly tested because GOARCH=mips and
			// GOARCH=mipsle are so similar, but it's good to have an extra test
			// to be sure.
			t.Parallel()
			options := optionsFromOSARCH("linux/mipsle/softfloat", sema)
			emuCheck(t, options)
			runTest("cgo/", options, t, nil, nil)
		})
		t.Run("glibc", func(t *testing.T) {
			// Link against the system glibc, dynamically, instead of the
			// musl that TinyGo builds. This needs the glibc development
			// files (crt1.o, libc.so and the headers).
			t.Parallel()
			if _, err := compileopts.GlibcLibDir(runtime.GOARCH); err != nil {
				t.Skip(err)
			}
			options := optionsFromTarget("", sema)
			options.Libc = "glibc"
			runTest("glibc/", options, t, nil, nil)
		})
	} else if runtime.GOOS == "windows" {
		if runtime.GOARCH != "386" {
			t.Run("Windows386", func(t *testing.T) {
				t.Parallel()
				runPlatTests(optionsFromOSARCH("windows/386", sema), tests, t)
			})
		}
	}
}

func TestESP32QEMU(t *testing.T) {
	t.Parallel()

	options := optionsFromTarget("esp32-qemu", sema)
	emuCheck(t, options)
	machines, err := exec.Command("qemu-system-xtensa", "-machine", "help").Output()
	if err != nil {
		t.Fatal("failed to list qemu-system-xtensa machines:", err)
	}
	if !regexp.MustCompile(`(?m)^esp32\s`).Match(machines) {
		t.Skip("qemu-system-xtensa does not support the ESP32 machine")
	}
	for _, name := range []string{"print.go", "recover.go"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runTest(name, options, t, nil, nil)
		})
	}
}

// gcStackNativeTests stress goroutine stacks and the GC. They run on the host
// and on the wasm targets. gcstacks.go is part of the main list of tests.
var gcStackNativeTests = []string{
	"gcdiff.go",
	"gcstacks-blocked.go",
	"gcstacks-exit.go",
	"gcstacks-panics.go",
	"gcstacks-queues.go",
	"gcstacks-runtimepanics.go",
	"gcstacks-sleepers.go",
	"gcstacks-stale.go",
}

// gcStackNativeSkipped are stack tests that do not work with the boehm GC and
// the schedulers the host uses.
var gcStackNativeSkipped = []struct{ name, reason string }{
	{"gcstacks-soak.go", "the host does not free the stacks of leaked goroutines"},
	{"gcstacks-scale.go", "collection time on the host depends on its scheduler"},
	{"gcstacks-finalizer.go", "finalizers do not run with the boehm GC"},
}

// gcStackTests are the tests for the wasm targets, where leaked goroutines can
// be freed.
var gcStackTests = append(slices.Clone(gcStackNativeTests), "gcstacks-soak.go")

func runGCStackTests(t *testing.T, options compileopts.Options) {
	t.Helper()
	for _, name := range gcStackTests {
		t.Run(name, func(t *testing.T) {
			if options.Target == "wasip3" && (name == "gcstacks-blocked.go" || name == "gcstacks-soak.go") {
				t.Skip("each goroutine is a thread, which the GC cannot free while it is blocked")
			}
			t.Parallel()
			runTest(name, options, t, nil, nil)
		})
	}

	// The collector must find the same live objects as one that never frees.
	t.Run("gcdiff.go-leaking", func(t *testing.T) {
		t.Parallel()
		leaking := options
		leaking.GC = "leaking"
		runTest("gcdiff.go", leaking, t, nil, nil)
	})

	// This one measures time, so it does not run in parallel with the others.
	t.Run("gcstacks-scale.go", func(t *testing.T) {
		scaleOptions := options
		if options.Target == "wasip3" {
			scaleOptions = wasip3MoreFibers(t, options)
		}
		runTest("gcstacks-scale.go", scaleOptions, t, nil, nil)
	})
}

// wasip3MoreFibers returns options for a target that inherits wasip3 and
// raises the wasmtime fiber limit. Each blocked wasip3 goroutine is a fiber,
// and wasmtime 51 allows 64 live fibers by default.
func wasip3MoreFibers(t *testing.T, options compileopts.Options) compileopts.Options {
	t.Helper()
	help, err := exec.Command("wasmtime", "run", "-S", "help").CombinedOutput()
	if err != nil || !bytes.Contains(help, []byte("max-fibers")) {
		// Older wasmtime versions have no fiber limit.
		return options
	}
	spec, err := compileopts.LoadTarget(&options)
	if err != nil {
		t.Fatal(err)
	}
	target, err := json.Marshal(map[string]any{
		"inherits": []string{"wasip3"},
		"emulator": strings.Replace(spec.Emulator, " -Sp3 ", " -Sp3 -Smax-fibers=4000 ", 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "wasip3-fibers.json")
	if err := os.WriteFile(path, target, 0o644); err != nil {
		t.Fatal(err)
	}
	options.Target = path
	return options
}

// runGCStackSizeTests runs the stack scanning test with goroutine stack sizes
// that are not multiples of the block size.
func runGCStackSizeTests(t *testing.T, options compileopts.Options) {
	t.Helper()
	for _, size := range []uint64{9001, 16393, 33333, 65545, 100003} {
		t.Run(fmt.Sprintf("gcstacks.go-stack-size-%d", size), func(t *testing.T) {
			t.Parallel()
			sized := options
			sized.StackSize = size
			runTest("gcstacks.go", sized, t, nil, nil)
		})
	}
}

// runWasmStackOverflowTests checks that a goroutine frame past the bottom of
// its stack stops the program instead of writing into the heap.
func runWasmStackOverflowTests(t *testing.T, options compileopts.Options) {
	t.Helper()
	t.Run("wasm-stack-overflow.go", func(t *testing.T) {
		t.Parallel()
		large := options
		large.StackSize = 256 << 10
		runTest("wasm-stack-overflow.go", large, t, []string{"3"}, nil)

		small := options
		small.StackSize = 32 << 10
		config, err := builder.NewConfig(&small)
		if err != nil {
			t.Fatal(err)
		}
		stdout := &bytes.Buffer{}
		_, err = buildAndRun("./testdata/wasm-stack-overflow.go", config, stdout, []string{"3"}, nil, 2*time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
			return cmd.Run()
		})
		if err == nil {
			t.Error("the stack overflow did not stop the program")
		}
		if !strings.Contains(stdout.String(), "fatal error: goroutine stack overflow") {
			t.Errorf("no stack overflow error in the output:\n%s", stdout.String())
		}
	})
}

func runPlatTests(options compileopts.Options, tests []string, t *testing.T) {
	emuCheck(t, options)

	spec, err := compileopts.LoadTarget(&options)
	if err != nil {
		t.Fatal("failed to load target spec:", err)
	}

	scheduler := options.Scheduler
	if scheduler == "" {
		scheduler = spec.Scheduler
	}

	// FIXME: this should really be:
	// isWebAssembly := strings.HasPrefix(spec.Triple, "wasm")
	isWASI := strings.HasPrefix(options.Target, "wasi")
	isWebAssembly := isWASI || strings.HasPrefix(options.Target, "wasm") || (options.Target == "" && strings.HasPrefix(options.GOARCH, "wasm"))
	isBaremetal := options.Target == "simavr" || options.Target == "cortex-m-qemu" || options.Target == "riscv-qemu"
	_, goMinor, err := goenv.GetGorootVersion()
	if err != nil {
		t.Fatal("could not get version:", goMinor)
	}

	for _, name := range tests {
		if name == "goroutines.go" && (scheduler == "threads" || scheduler == "cores") {
			// This test intentionally checks concurrent scheduling by comparing
			// output order, so only run it with non-threaded schedulers.
			continue
		}
		if name == "timer_node_reuse_gc.go" {
			// Other targets are too slow or lack 64-bit atomics.
			isHost := options.Target == "" && options.GOOS == goenv.Get("GOOS") && options.GOARCH == goenv.Get("GOARCH")
			if !isHost && options.Target != "wasip1" && options.Target != "riscv-qemu" {
				continue
			}
		}
		if (name == "coreassign.go" || name == "coreswake.go") && scheduler != "cores" {
			// These tests need the cores scheduler.
			continue
		}
		if name == "slicegrow.go" && (isBaremetal || spec.GC == "leaking") {
			// These targets grow slices to the next power of two.
			continue
		}
		if options.GOOS == "linux" && (options.GOARCH == "arm" || options.GOARCH == "386" || options.GOARCH == "mips" || options.GOARCH == "mipsle") {
			switch name {
			case "timers.go":
				// Timer tests do not work because syscall.seek is implemented
				// as Assembly in mainline Go and causes linker failure
				continue
			}
		}
		if options.GOOS == "linux" && options.GOARCH == "mips" {
			if name == "cgo/" {
				// CGo isn't supported yet on big-endian systems (needs updates
				// to bitfield access methods).
				continue
			}
		}
		if name == "go1.27.go" && goMinor < 27 {
			// Generic methods need Go 1.27.
			continue
		}
		if options.Target == "cortex-m-qemu" && goMinor >= 27 && name == "json.go" {
			// Go 1.27 jsonv2 exceeds the LM3S6965's 256KiB flash. json.go
			// is still covered by larger targets such as riscv-qemu.
			continue
		}
		if options.Target == "cortex-m-qemu" && name == "gcstacks.go" {
			// Too many goroutines for the LM3S6965's RAM.
			continue
		}
		if options.Target == "riscv-qemu" && name == "gcstacks.go" && scheduler == "tasks" {
			// Other targets cover the tasks scheduler, and this run takes 34 seconds.
			continue
		}
		if options.Target == "simavr" {
			// Not all tests are currently supported on AVR.
			// Skip the ones that aren't.
			switch name {
			case "reflect.go", "reflect-method-values.go", "reflect-promoted-lookup.go", "typeassert-typeid.go":
				// Reflect tests do not run correctly, probably because of the
				// limited amount of memory.
				continue

			case "aggregatestorage.go", "stringfrombytes_stress.go", "sync-contention.go", "goroutine-waves.go":
				// Needs more RAM than AVR has.
				continue

			case "slicebounds.go":
				// Reslicing returns wrong lengths on AVR, also without the len <= cap assume.
				continue

			case "map_bigkey.go":
				// Compiler generates many large stack temporaries for [256]byte
				// map keys, overflowing the goroutine stack (384 bytes).
				continue

			case "gc.go", "gc-register-root.go":
				// High mark false positive rate, and runtime.GC does not
				// return. See the finalizerinvariants.go exclusion below.
				continue

			case "chanrecover.go":
				// runtime.GC in testdata/chanrecover.go crashes in the AVR stack scanner.
				continue

			case "gcstacks.go":
				// Too many goroutines for the available RAM.
				continue

			case "buildinfo.go", "json.go", "localtypes.go", "stdlib.go", "testing.go":
				// Too big for AVR. Doesn't fit in flash/RAM.
				continue

			case "cgo/":
				// CGo function pointers don't work on AVR (needs LLVM 16 and
				// some compiler changes).
				continue

			case "timers.go":
				// Crashes starting with Go 1.23.
				// Bug: https://github.com/llvm/llvm-project/issues/104032
				continue

			default:
			}
		}
		if options.Target == "wasip2" || options.Target == "wasip3" {
			switch name {
			case "cgo/":
				// waisp2 use our own libc; cgo tests fail
				continue
			}
		}
		if options.GOOS == "windows" {
			switch name {
			case "signal.go":
				// The Windows runtime does not deliver signals.
				continue
			}
		}
		if isWebAssembly || isBaremetal {
			switch name {
			case "signal.go":
				// Signals only work on POSIX-like systems.
				continue
			}
		}
		if options.Target != "wasm" {
			switch name {
			case "finalizer.go", "finalizerbits.go", "finalizeridle.go", "finalizerlarge.go":
				// These tests require deterministic finalization on target wasm.
				// finalizerinvariants.go covers other block GC targets.
				continue
			}
		}
		if options.Target == "simavr" {
			switch name {
			case "finalizerinvariants.go":
				// Skip because runtime.GC does not return. See the gc.go exclusion above.
				continue
			}
		}
		name := name // redefine to avoid race condition
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testOptions := compileopts.Options(options)
			switch name {
			case "chanrecover.go", "finalizerinvariants.go", "finalizerlarge.go", "interface.go", "interface-blank.go":
				testOptions.Tags = append(append([]string(nil), options.Tags...), "runtime_asserts")
			}
			if testOptions.Target == "simavr" && (name == "math.go" || name == "string.go") {
				// These tests exceed simavr's default 384-byte goroutine stack.
				testOptions.StackSize = 512
			}
			if testOptions.Target == "cortex-m-qemu" && name == "reflect-method-values.go" {
				testOptions.StackSize = 8192
			}
			runTest(name, testOptions, t, nil, nil)
		})
	}
	if !strings.HasPrefix(spec.Emulator, "simavr ") {
		t.Run("env.go", func(t *testing.T) {
			t.Parallel()
			runTest("env.go", options, t, []string{"first", "second"}, []string{"ENV1=VALUE1", "ENV2=VALUE2"})
		})
	}
	// wasip3 requires the threads scheduler.
	if isWebAssembly && options.Target != "wasip3" {
		t.Run("alias.go-scheduler-none", func(t *testing.T) {
			t.Parallel()
			options := compileopts.Options(options)
			options.Scheduler = "none"
			runTest("alias.go", options, t, nil, nil)
		})
	}
	if options.Target == "" || isWASI {
		t.Run("filesystem.go", func(t *testing.T) {
			t.Parallel()
			runTest("filesystem.go", options, t, nil, nil)
		})
		t.Run("filechdir.go", func(t *testing.T) {
			t.Parallel()
			runTest("filechdir.go", options, t, nil, nil)
		})
	}
	if options.Target == "" && (options.GOOS == "darwin" || options.GOOS == "linux") {
		t.Run("syscall.go", func(t *testing.T) {
			t.Parallel()
			runTest("syscall.go", options, t, nil, nil)
		})
	}
	if options.Target == "wasm" || isBaremetal {
		t.Run("devnull.go", func(t *testing.T) {
			t.Parallel()
			runTest("devnull.go", options, t, nil, nil)
		})
	}
	if options.Target == "" || options.Target == "wasm" || isWASI {
		t.Run("rand.go", func(t *testing.T) {
			t.Parallel()
			runTest("rand.go", options, t, nil, nil)
		})
	}
	t.Run("recover.go", func(t *testing.T) {
		t.Parallel()
		runTest("recover.go", options, t, nil, nil)
	})
	if isWebAssembly && options.Target != "wasip3" {
		t.Run("recover-explicit.go", func(t *testing.T) {
			t.Parallel()
			options := compileopts.Options(options)
			options.Scheduler = "none"
			options.PanicUnwind = "explicit"
			runTest("recover-explicit.go", options, t, nil, nil)
		})
		t.Run("calls.go-unwind-none", func(t *testing.T) {
			t.Parallel()
			options := compileopts.Options(options)
			options.PanicUnwind = "none"
			runTest("calls.go", options, t, nil, nil)
		})
	}
}

// runGCLivenessTest runs testdata/gc-liveness-repro.go. Only targets with
// stack objects can lose a GC root the way it reproduces, so it is registered
// per wasm target instead of being part of the shared test list.
func runGCLivenessTest(options compileopts.Options, t *testing.T) {
	t.Run("gc-liveness-repro.go", func(t *testing.T) {
		t.Parallel()
		runTest("gc-liveness-repro.go", options, t, nil, nil)
	})
}

func TestWASINoSchedulerPoll(t *testing.T) {
	if testing.Short() {
		t.Skip("WASI test needs a cross-target runner")
	}
	t.Parallel()
	opts := optionsFromTarget("wasip1", sema)
	opts.Opt = "0"
	opts.Scheduler = "none"
	config, err := builder.NewConfig(&opts)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{"timeout", "", "timed out\nbad fd: 8\n"},
		{"ready", "x", "ready: 1 <nil> x\nexpired: 0 i/o timeout\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer writer.Close()
			if tc.input != "" {
				if _, err := writer.Write([]byte(tc.input)); err != nil {
					t.Fatal(err)
				}
			}

			output := &bytes.Buffer{}
			_, err = buildAndRun("testdata/wasi-poll-noscheduler.go", config, output, []string{tc.name}, nil, time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
				cmd.Stdin = reader
				return cmd.Run()
			})
			if err != nil {
				t.Fatal(err)
			}
			checkOutputData(t, []byte(tc.want), output.Bytes())
		})
	}
}
