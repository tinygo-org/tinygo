package compiler

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

// CheckStackSize must not accept less than the alignment in the LLVM data layout.
func TestStackAlignment(t *testing.T) {
	stackField := regexp.MustCompile(`-S(\d+)`)
	for _, options := range []compileopts.Options{
		{Target: "gameboy-advance"},
		{Target: "hifive1b"},
		{Target: "maixbit"},
		{Target: "nintendoswitch"},
		{Target: "pico"},
		{Target: "pico2"},
		{Target: "wasip1"},
		{GOOS: "darwin", GOARCH: "arm64"},
		{GOOS: "linux", GOARCH: "386"},
		{GOOS: "linux", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "arm", GOARM: "6"},
		{GOOS: "linux", GOARCH: "arm64"},
		{GOOS: "linux", GOARCH: "mips", GOMIPS: "softfloat"},
		{GOOS: "linux", GOARCH: "mipsle", GOMIPS: "softfloat"},
		{GOOS: "windows", GOARCH: "386"},
		{GOOS: "windows", GOARCH: "amd64"},
	} {
		target, err := compileopts.LoadTarget(&options)
		if err != nil {
			t.Fatal(err)
		}
		config := &compileopts.Config{Options: &options, Target: target}
		machine, err := NewTargetMachine(&Config{
			Triple:          config.Triple(),
			CPU:             config.CPU(),
			Features:        config.Features(),
			ABI:             config.ABI(),
			CodeModel:       config.CodeModel(),
			RelocationModel: config.RelocationModel(),
		})
		if err != nil {
			t.Fatal(err)
		}
		data := machine.CreateTargetData()
		layout := data.String()
		data.Dispose()
		machine.Dispose()
		match := stackField.FindStringSubmatch(layout)
		if match == nil {
			t.Errorf("%s has no stack alignment in %s", config.Triple(), layout)
			continue
		}
		bits, err := strconv.ParseUint(match[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if size := bits / 8 / 2; compileopts.CheckStackSize(config.Triple(), size) == nil {
			t.Errorf("CheckStackSize(%q, %d) accepts less than the alignment in %s", config.Triple(), size, layout)
		}
	}
}

func TestMisalignedStackSize(t *testing.T) {
	for _, file := range []string{"goroutine.go", "lenrange-wasmexport.go"} {
		options := &compileopts.Options{Target: "wasm"}
		target, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatal(err)
		}
		target.DefaultStackSize = 8200
		mod, errs := testCompileForTarget(t, options, target, file, "", false)
		mod.Dispose()
		if len(errs) == 0 {
			t.Errorf("%s compiled with a misaligned stack size", file)
		}
		for _, err := range errs {
			if !strings.Contains(err.Error(), "stack size 8200 must be a multiple of 16 for") {
				t.Errorf("%s: unexpected error: %v", file, err)
			}
		}
	}
}
