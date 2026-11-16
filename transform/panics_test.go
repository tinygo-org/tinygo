package transform_test

import (
	"go/types"
	"sort"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/compiler"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"github.com/tinygo-org/tinygo/loader"
	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

// compileRuntimeForTesting compiles only the runtime package for wasip1.
func compileRuntimeForTesting(t *testing.T) llvm.Module {
	options := &compileopts.Options{Target: "wasip1"}
	target, err := compileopts.LoadTarget(options)
	if err != nil {
		t.Fatal("failed to load target:", err)
	}
	config := &compileopts.Config{Options: options, Target: target}
	compilerConfig := &compiler.Config{
		Triple:             config.Triple(),
		Features:           config.Features(),
		ABI:                config.ABI(),
		GOOS:               config.GOOS(),
		GOARCH:             config.GOARCH(),
		CodeModel:          config.CodeModel(),
		RelocationModel:    config.RelocationModel(),
		Scheduler:          config.Scheduler(),
		AutomaticStackSize: config.AutomaticStackSize(),
		DefaultStackSize:   config.StackSize(),
		NeedsStackObjects:  config.NeedsStackObjects(),
		PanicStrategy:      config.PanicStrategy(),
		PanicUnwind:        config.PanicUnwind(),
	}
	machine, err := compiler.NewTargetMachine(compilerConfig)
	if err != nil {
		t.Fatal("failed to create target machine:", err)
	}
	defer machine.Dispose()

	lprogram, err := loader.Load(config, "./testdata/allocs2.go", types.Config{
		Sizes: compiler.Sizes(machine),
	})
	if err != nil {
		t.Fatal("failed to load runtime:", err)
	}
	if err := lprogram.Parse(); err != nil {
		t.Fatal("could not parse runtime:", err)
	}
	program := lprogram.LoadSSA()
	pkg := lprogram.Packages["runtime"]
	ssaPkg := program.Package(pkg.Pkg)
	ssaPkg.Build()
	mod, errs := compiler.CompilePackage("runtime", pkg, ssaPkg, machine, compilerConfig, false)
	if errs != nil {
		for _, err := range errs {
			t.Error(err)
		}
		t.FailNow()
	}
	return mod
}

// The panic helper skip list is matched by name. It must stay in sync with
// the //go:noheap pragma that makes the return path of the helpers safe.
func TestUnwindOnlyPanics(t *testing.T) {
	mod := compileRuntimeForTesting(t)
	defer mod.Dispose()

	hasAttr := func(fn llvm.Value) bool {
		return !fn.GetStringAttributeAtIndex(-1, llvmutil.NoHeapAttrName).IsNil()
	}

	var names []string
	for name := range transform.UnwindOnlyPanics {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fn := mod.NamedFunction(name)
		if fn.IsNil() || fn.IsDeclaration() {
			t.Errorf("%s is in the skip list but is not defined in the runtime", name)
		} else if !hasAttr(fn) {
			t.Errorf("%s is in the skip list but is not //go:noheap", name)
		}
	}

	// Functions that end in Panic but are not helpers called by compiled code.
	notHelpers := map[string]bool{
		"runtime.printPanic":        true,
		"runtime.printRuntimePanic": true,
		"runtime.rewindPanic":       true,
		"runtime.runtimePanic":      true,
	}
	for fn := mod.FirstFunction(); !fn.IsNil(); fn = llvm.NextFunction(fn) {
		name := fn.Name()
		if !strings.HasPrefix(name, "runtime.") || !(strings.HasSuffix(name, "Panic") || strings.HasSuffix(name, "PanicAt")) {
			continue
		}
		if fn.IsDeclaration() || notHelpers[name] {
			continue
		}
		if !hasAttr(fn) {
			t.Errorf("%s ends in Panic or PanicAt but is not //go:noheap", name)
		}
		if !transform.UnwindOnlyPanics[name] {
			t.Errorf("%s ends in Panic or PanicAt but is not in the skip list", name)
		}
	}
}
