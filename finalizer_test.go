package main

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBoehmFinalizerInterior(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		target, scheduler string
	}{
		{"wasm", "asyncify"},
		{"wasm", "none"},
		{"", "tasks"},
		{"", "threads"},
		{"", "none"},
	} {
		if test.target == "" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			continue
		}
		t.Run(test.target+"/"+test.scheduler, func(t *testing.T) {
			t.Parallel()
			options := optionsFromTarget(test.target, sema)
			options.GC = "boehm"
			options.Scheduler = test.scheduler
			options.Tags = append(options.Tags, "runtime_asserts")
			options.GlobalValues = map[string]map[string]string{
				"main": {"finalizerTestMode": "interior"},
			}
			runTest("finalizer.go", options, t, nil, nil)
		})
	}
}

func TestBoehmFinalizerInteriorInvalid(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("host finalizers need Linux or Darwin")
	}
	options := optionsFromTarget("", sema)
	options.GC = "boehm"
	program := buildProgram(t, "testdata/finalizer.go", options)
	for _, name := range []string{"interior-pointer", "interior-large"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			output, err := exec.CommandContext(ctx, program, name).CombinedOutput()
			if err == nil || !strings.Contains(string(output), "pointer not at beginning of allocated block") {
				t.Fatalf("interior registration result: %v\n%s", err, output)
			}
		})
	}
}

func TestFinalizerRunnerRegistration(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		target, gc, scheduler string
	}{
		{"wasm", "boehm", "asyncify"},
		{"wasm", "conservative", "asyncify"},
		{"", "boehm", "tasks"},
		{"", "boehm", "threads"},
	} {
		if test.target == "" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			continue
		}
		t.Run(test.target+"/"+test.gc+"/"+test.scheduler, func(t *testing.T) {
			t.Parallel()
			options := optionsFromTarget(test.target, sema)
			options.GC = test.gc
			options.Scheduler = test.scheduler
			options.GlobalValues = map[string]map[string]string{
				"main": {"finalizerIdleMode": "registration"},
			}
			runTest("finalizeridle.go", options, t, nil, nil)
		})
	}
}
