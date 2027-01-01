package testing

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const wantFailureOutput = `--- FAIL: TestBar (0.00s)
    log Bar
    log g
        h
        i
        
    --- FAIL: TestBar/Bar2 (0.00s)
        log Bar2
            a
            b
            c
        failed
        after failed
    --- FAIL: TestBar/Bar4 (0.00s)
        fatal
    log Bar end
--- FAIL: TestAllLowercase (0.00s)
    --- FAIL: TestAllLowercase/BETA (0.00s)
        expected lowercase name, got BETA
    --- FAIL: TestAllLowercase/BELTA (0.00s)
        expected lowercase name, got BELTA
`

func TestFailureOutput(t *T) {
	verbose, parallel := flagVerbose, flagParallel
	flagVerbose, flagParallel = false, 2
	defer func() { flagVerbose, flagParallel = verbose, parallel }()

	testCtx := newTestContext(newMatcher(fakeMatchString, ".*/B", "-test.run", ""), time.Time{})
	ctx, cancelCtx := context.WithCancel(context.Background())
	defer cancelCtx()
	root := &T{
		common: common{
			output:    &logger{},
			ctx:       ctx,
			cancelCtx: cancelCtx,
			barrier:   make(chan struct{}),
			signal:    make(chan bool, 1),
		},
		context: testCtx,
	}
	for _, test := range []struct {
		name string
		f    func(*T)
		ok   bool
	}{
		{"TestFoo", outputTestFoo, true},
		{"TestBar", outputTestBar, false},
		{"TestAllLowercase", outputTestAllLowercase, false},
	} {
		if ok := root.Run(test.name, test.f); ok != test.ok {
			t.Errorf("Run(%q) returned %t, want %t", test.name, ok, test.ok)
		}
	}
	if !root.Failed() {
		t.Error("the parent of the failed tests did not fail")
	}
	got := stripTestTimes(root.output.b.String())
	if got != wantFailureOutput {
		t.Errorf("output:\n%s\nwant:\n%s", got, wantFailureOutput)
	}
}

func stripTestTimes(output string) string {
	return regexp.MustCompile(`\([0-9]\.[0-9][0-9]s\)`).ReplaceAllLiteralString(output, "(0.00s)")
}

// captureStdout returns what f writes to os.Stdout.
func captureStdout(t *T, f func()) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "stdout")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = file
	func() {
		defer func() { os.Stdout = stdout }()
		f()
	}()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

func TestVerboseOutput(t *T) {
	verbose, parallel, count, run, skip := flagVerbose, flagParallel, flagCount, flagRunRegexp, flagSkipRegexp
	defer func() {
		flagVerbose, flagParallel, flagCount, flagRunRegexp, flagSkipRegexp = verbose, parallel, count, run, skip
	}()
	flagVerbose, flagParallel, flagCount, flagRunRegexp, flagSkipRegexp = true, 1, 1, "TestParent", ""

	var ran, ok bool
	output := captureStdout(t, func() {
		ran, ok = runTests(fakeMatchString, []InternalTest{
			{"TestParent", func(t *T) {
				t.Run("parallel", func(t *T) {
					t.Parallel()
				})
			}},
			{"TestFiltered", func(t *T) {
				t.Error("-test.run did not filter this test")
			}},
		}, time.Time{})
	})
	if !ran || !ok {
		t.Errorf("runTests() = %t, %t, want true, true", ran, ok)
	}
	const want = `=== RUN   TestParent
=== RUN   TestParent/parallel
=== PAUSE TestParent/parallel
=== CONT  TestParent/parallel
--- PASS: TestParent (0.00s)
    --- PASS: TestParent/parallel (0.00s)
`
	if got := stripTestTimes(output); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}

func TestBenchmarkOutput(t *T) {
	verbose, skip, bench := flagVerbose, flagSkipRegexp, *matchBenchmarks
	defer func() { flagVerbose, flagSkipRegexp, *matchBenchmarks = verbose, skip, bench }()
	flagVerbose, flagSkipRegexp, *matchBenchmarks = false, "", ".*"

	var ok bool
	output := captureStdout(t, func() {
		ok = runBenchmarks(fakeMatchString, []InternalBenchmark{
			{"BenchmarkSkip", func(b *B) { b.Skip("skip message") }},
			{"BenchmarkSkipf", func(b *B) { b.Skipf("skip message %d", 2) }},
			{"BenchmarkSubSkip", func(b *B) {
				b.Run("skipped", func(b *B) { b.Skip("sub skip message") })
			}},
			{"BenchmarkFail", func(b *B) { b.Fatal("fail message") }},
		})
	})
	if ok {
		t.Error("runBenchmarks() = true, want false")
	}
	const want = `--- FAIL: BenchmarkFail
    fail message
`
	if output != want {
		t.Errorf("output:\n%s\nwant:\n%s", output, want)
	}
}

// TestBenchmarkFuncOutput checks that the Benchmark function prints nothing.
func TestBenchmarkFuncOutput(t *T) {
	verbose, duration := flagVerbose, benchTime
	defer func() { flagVerbose, benchTime = verbose, duration }()
	benchTime = benchTimeFlag{n: 10}

	for _, flagVerbose = range []bool{false, true} {
		for _, test := range []struct {
			name string
			f    func(*B)
			n    int
		}{
			{"Log", func(b *B) { b.Log("message") }, 10},
			{"Sub", func(b *B) {
				b.Log("message")
				b.Run("sub", func(b *B) { b.Log("sub message") })
			}, 1},
			{"Skip", func(b *B) { b.Skip("skip message") }, 0},
			{"Fail", func(b *B) { b.Fatal("fail message") }, 0},
		} {
			var result BenchmarkResult
			output := captureStdout(t, func() { result = Benchmark(test.f) })
			if output != "" {
				t.Errorf("%s with verbose=%t: output %q, want none", test.name, flagVerbose, output)
			}
			if result.N != test.n {
				t.Errorf("%s with verbose=%t: N = %d, want %d", test.name, flagVerbose, result.N, test.n)
			}
		}
	}
}

func outputTestFoo(t *T) {
	t.Log("log Foo.a")
	t.Log("log Foo.b")
}

func outputTestBar(t *T) {
	t.Log("log Bar")
	t.Log("log g\nh\ni\n")
	t.Run("Bar1", func(t *T) {})
	t.Run("Bar2", func(t *T) {
		t.Log("log Bar2\na\nb\nc")
		t.Error("failed")
		t.Log("after failed")
	})
	t.Run("Bar3", func(t *T) {})
	t.Run("BarParallel", func(t *T) {
		started := make(chan struct{})
		release := make(chan struct{})
		go func() {
			<-started
			<-started
			close(release)
		}()
		for range 2 {
			t.Run("child", func(t *T) {
				t.Parallel()
				started <- struct{}{}
				<-release
			})
		}
	})
	t.Run("BarNestedParallel", func(t *T) {
		for range 2 {
			t.Run("parent", func(t *T) {
				t.Parallel()
				t.Run("middle", func(t *T) {
					t.Run("leaf", func(t *T) {
						t.Parallel()
					})
				})
			})
		}
	})
	cleanups := 0
	t.Run("BarManyCleanups", func(t *T) {
		for range 100 {
			t.Cleanup(func() {
				cleanups++
			})
		}
	})
	if cleanups != 100 {
		t.Errorf("ran %d cleanups, want 100", cleanups)
	}
	cleaned := false
	t.Run("BarCleanupSkip", func(t *T) {
		t.Cleanup(func() {
			cleaned = true
		})
		t.Cleanup(t.SkipNow)
	})
	if !cleaned {
		t.Error("cleanup after SkipNow did not run")
	}
	t.Run("Bar4", func(t *T) {
		t.Fatal("fatal")
		t.Log("after fatal")
	})
	t.Run("Bar5", func(t *T) {
		t.SkipNow()
		t.Error("after skip")
	})
	t.Log("log Bar end")
}

func outputTestAllLowercase(t *T) {
	for _, name := range []string{"alpha", "BETA", "gamma", "BELTA"} {
		t.Run(name, func(t *T) {
			if name[0] != 'a' {
				t.Errorf("expected lowercase name, got %s", name)
			}
		})
	}
}
