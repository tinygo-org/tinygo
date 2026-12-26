package testing

import (
	"context"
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
	got := regexp.MustCompile(`\([0-9]\.[0-9][0-9]s\)`).ReplaceAllLiteralString(root.output.b.String(), "(0.00s)")
	if got != wantFailureOutput {
		t.Errorf("output:\n%s\nwant:\n%s", got, wantFailureOutput)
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
