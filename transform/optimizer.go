package transform

import (
	"errors"
	"fmt"
	"go/token"
	"os"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/compiler/ircheck"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

const indirectABIRoots = "tinygo.indirect-abi"

// suspendIndirectABIRoots lets reachability passes see dead code. Call the
// returned function before running passes that can rewrite signatures.
func suspendIndirectABIRoots(mod llvm.Module) func() {
	global := mod.NamedGlobal(indirectABIRoots)
	if global.IsNil() {
		return func() {}
	}
	init := global.Initializer()
	names := make([]string, init.Type().ArrayLength())
	for i := range names {
		fn := init.Operand(i)
		for !fn.IsAConstantExpr().IsNil() && fn.OperandsCount() == 1 {
			fn = fn.Operand(0)
		}
		names[i] = fn.Name()
	}
	llvmutil.RemoveGlobalReferences(mod, "llvm.used", indirectABIRoots)

	return func() {
		var roots []llvm.Value
		for _, name := range names {
			if fn := mod.NamedFunction(name); !fn.IsNil() {
				roots = append(roots, fn)
			}
		}
		if len(roots) != 0 {
			llvmutil.AppendToGlobal(mod, "llvm.used", roots...)
			llvmutil.AppendToGlobal(mod, indirectABIRoots, roots...)
		}
	}
}

// OptimizePackage runs optimization passes over the LLVM module for the given
// Go package.
func OptimizePackage(mod llvm.Module, config *compileopts.Config) {
	_, speedLevel, _ := config.OptLevel()

	// Run TinyGo-specific optimization passes.
	if speedLevel > 0 {
		OptimizeMaps(mod)
	}
}

// stringEqualInlineLimit returns the maximum length of a constant string for
// which a comparison is expanded inline instead of calling
// runtime.stringEqual. The limits were chosen by measuring code size on a few
// programs on Cortex-M, RISC-V, WebAssembly and x86-64:
//
//   - At -opt=z, a call to runtime.stringEqual is only a few instructions, so
//     only expand comparisons that need a single native word load.
//   - At -opt=s, expanding up to 8 bytes (two loads on 32-bit targets) is
//     smaller than the inlined and unrolled byte loop LLVM otherwise produces.
//   - When optimizing for speed, expand up to 16 bytes.
//   - Targets without fast unaligned loads compare byte by byte, which costs
//     about as much as a call already at 2-3 bytes.
func stringEqualInlineLimit(mod llvm.Module, config *compileopts.Config, fastUnaligned bool) int {
	_, _, sizeLevel := config.OptLevel()
	if sizeLevel == 0 {
		return 16
	}
	if !fastUnaligned {
		return 2
	}
	if sizeLevel == 1 {
		return 8
	}
	targetData := llvm.NewTargetData(mod.DataLayout())
	defer targetData.Dispose()
	return targetData.PointerSize()
}

// hasFastUnalignedAccess returns whether the target can load a misaligned
// 16/32/64-bit integer with a single instruction (or at most two, like
// lwl/lwr on MIPS), instead of the backend splitting the load into bytes.
func hasFastUnalignedAccess(config *compileopts.Config) bool {
	features := config.Features()
	if strings.Contains(features, "+strict-align") {
		return false
	}
	arch, _, _ := strings.Cut(config.Triple(), "-")
	switch {
	case arch == "x86_64", arch == "i386", arch == "i686", arch == "aarch64", arch == "arm64",
		arch == "wasm32", arch == "wasm64":
		return true
	case strings.HasPrefix(arch, "thumbv7"), strings.HasPrefix(arch, "thumbv8"),
		strings.HasPrefix(arch, "armv6"), strings.HasPrefix(arch, "armv7"), strings.HasPrefix(arch, "armv8"):
		// ARMv6 and later (except ARMv6-M, which is thumbv6m) support
		// unaligned word and halfword loads.
		return true
	case strings.HasPrefix(arch, "riscv"):
		return strings.Contains(features, "+unaligned-scalar-mem") || strings.Contains(features, "+fast-unaligned-access")
	case strings.HasPrefix(arch, "mips"):
		// lwl/lwr.
		return true
	}
	return false
}

// Optimize runs a number of optimization and transformation passes over the
// given module. Some passes are specific to TinyGo, others are generic LLVM
// passes.
//
// Please note that some optimizations are not optional, thus Optimize must
// always be run before emitting machine code.
func Optimize(mod llvm.Module, config *compileopts.Config) []error {
	optLevel, speedLevel, _ := config.OptLevel()

	// Make sure these functions are kept in tact during TinyGo transformation passes.
	for _, name := range functionsUsedInTransforms {
		if mod.NamedFunction(name).IsNil() {
			panic(fmt.Errorf("missing core function %q", name))
		}
	}
	exported := exportFunctions(mod, functionsUsedInTransforms)

	// Without the optimizer no //go:nopanic check is proven, so the checks
	// panic as usual.
	if speedLevel == 0 {
		LowerNoPanic(mod)
	}

	if errs := CheckNoRuntime(mod); len(errs) != 0 {
		return errs
	}

	// run a check of all of our code
	if config.VerifyIR() {
		errs := ircheck.Module(mod)
		if errs != nil {
			return errs
		}
	}

	opts := llvm.NewPassBuilderOptions()
	defer opts.Dispose()
	prepPasses := "globaldce,globalopt,ipsccp," + instcombine() + ",adce,function-attrs"
	if speedLevel > 0 {
		// Run some preparatory passes for the Go optimizer.
		blockGlobalAllocPromotion(mod)
		err := mod.RunPasses(prepPasses, llvm.TargetMachine{}, opts)
		removeGlobalAllocPromotionMarker(mod)
		if err != nil {
			return []error{fmt.Errorf("could not build pass pipeline: %w", err)}
		}
		// Run TinyGo-specific optimization passes.
		OptimizeStringToBytes(mod)
		OptimizeStringFromBytes(mod)
		if config.LargeStack() {
			OptimizeStringFromBytesStack(mod)
		}
	}

	if speedLevel > 0 {
		// Inline the calls that the compiler marked alwaysinline, such as the
		// calls of range-over-func loops, so that the escape analysis sees
		// through them. The call graph inliner also inlines calls that become
		// direct while inlining, such as the yield call of an inlined iterator.
		if err := mod.RunPasses("cgscc(inline<only-mandatory>)", llvm.TargetMachine{}, opts); err != nil {
			return []error{fmt.Errorf("could not inline marked calls: %w", err)}
		}
		OptimizeAllocs(mod, nil, config.MaxStackAlloc(), config.LargeStack(), nil)
	}

	// Must be run at any optimization level.
	if err := optimizeInterfaces(mod, config); err != nil {
		return []error{err}
	}

	errs := LowerInterrupts(mod)
	if len(errs) > 0 {
		return errs
	}

	// Update capture attributes after interface lowering so OptimizeAllocs
	// can use them at every optimization level.
	switch speedLevel {
	case 0: // -opt=0
		if err := mod.RunPasses("function-attrs", llvm.TargetMachine{}, opts); err != nil {
			return []error{fmt.Errorf("could not run function-attrs: %w", err)}
		}
	default:
		blockGlobalAllocPromotion(mod)
		// Forward copies into read-only call arguments before SROA splits
		// their sources into per-field stores.
		err := mod.RunPasses(prepPasses+",function(memcpyopt)", llvm.TargetMachine{}, opts)
		removeGlobalAllocPromotionMarker(mod)
		if err != nil {
			return []error{fmt.Errorf("could not build pass pipeline: %w", err)}
		}
	}

	// Run TinyGo-specific interprocedural optimizations.
	if config.Options.PrintAllocs != nil && config.Options.PrintAllocsCover {
		// The go coverage tool expects this header before any blocks.
		fmt.Fprintln(os.Stderr, "mode: set")
	}
	OptimizeAllocs(mod, config.Options.PrintAllocs, config.MaxStackAlloc(), config.LargeStack(),
		func(pos token.Position, reason string) {
			var line string
			if config.Options.PrintAllocsCover {
				line = FormatAllocCover(pos)
			} else {
				line = FormatAllocReason(pos, reason)
			}
			if line != "" {
				fmt.Fprintln(os.Stderr, line)
			}
		},
	)

	switch speedLevel {
	case 0: // -opt=0
		// Clean up some leftover symbols of the previous transformations.
		err := mod.RunPasses("globaldce", llvm.TargetMachine{}, opts)
		if err != nil {
			return []error{fmt.Errorf("could not build pass pipeline: %w", err)}
		}
	default:
		OptimizeStringToBytes(mod)
		OptimizeStringFromBytes(mod)
		fastUnaligned := hasFastUnalignedAccess(config)
		OptimizeStringEqual(mod, stringEqualInlineLimit(mod, config, fastUnaligned), fastUnaligned)
	}

	if speedLevel > 0 && config.PanicUnwind() == "asyncify" {
		AddUnwindAssumptions(mod)
	}

	if config.VerifyIR() {
		if errs := ircheck.Module(mod); errs != nil {
			return errs
		}
	}
	if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
		return []error{errors.New("optimizations caused a verification failure")}
	}

	// After TinyGo-specific transforms have finished, undo exporting these functions.
	exported.restore()

	// Run the ThinLTO pre-link passes, meant to be run on each individual
	// module. This saves compilation time compared to "default<#>" and is meant
	// to better match the optimization passes that are happening during
	// ThinLTO.
	po := llvm.NewPassBuilderOptions()
	defer po.Dispose()
	pipelineLevel := optLevel
	if llvm.VersionMajor >= 23 && (pipelineLevel == "Os" || pipelineLevel == "Oz") {
		// LLVM 23 removed the Os/Oz pipeline levels. Use O2 instead, since
		// the optsize/minsize function attributes are already set elsewhere.
		pipelineLevel = "O2"
	}
	passes := fmt.Sprintf("thinlto-pre-link<%s>", pipelineLevel)
	if speedLevel > 0 {
		// Remove late-folded branches before GC roots make their globals escape.
		// See https://github.com/tinygo-org/tinygo/pull/6256#issuecomment-6879072850.
		passes += ",function(" + instcombine() + ",simplifycfg),globalopt,globaldce"
	}
	blockGlobalAllocPromotion(mod)
	err := mod.RunPasses(passes, llvm.TargetMachine{}, po)
	removeGlobalAllocPromotionMarker(mod)
	if err != nil {
		return []error{fmt.Errorf("could not build pass pipeline: %w", err)}
	}

	// Keep these temporary roots through the ThinLTO pre-link pipeline, which
	// can run argument promotion and reconstruct the oversized signatures.
	if !mod.NamedGlobal(indirectABIRoots).IsNil() {
		llvmutil.RemoveGlobalReferences(mod, "llvm.used", indirectABIRoots)
		cleanupOptions := llvm.NewPassBuilderOptions()
		defer cleanupOptions.Dispose()
		if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, cleanupOptions); err != nil {
			return []error{fmt.Errorf("could not run final globaldce pass: %w", err)}
		}
	}

	if errs := CheckNoPanic(mod); len(errs) != 0 {
		return errs
	}

	if config.Options.PrintBounds != nil {
		PrintBoundsChecks(mod, config.Options.PrintBounds, func(pos token.Position, kind string) {
			fmt.Fprintln(os.Stderr, FormatBoundsCheck(pos, kind))
		})
	}

	if config.Scheduler() == "none" {
		// Check only after temporary ABI roots have been removed and dead code
		// eliminated. Otherwise, a dead function kept alive solely to prevent
		// argument promotion can produce a spurious scheduler error.
		if uses := getUses(mod.NamedFunction("internal/task.start")); len(uses) > 0 {
			errs := []error{}
			for _, call := range uses {
				errs = append(errs, errorAt(call, "attempted to start a goroutine without a scheduler"))
			}
			return errs
		}
	}

	hasGCPass := MakeGCStackSlots(mod)
	if config.ShadowStack() && MakeShadowFrames(mod) {
		hasGCPass = true
	}
	if hasGCPass {
		if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
			return []error{errors.New("GC pass caused a verification failure")}
		}
	}

	return nil
}

// instcombine returns the appropriate instcombine pass name for the current LLVM version.
func instcombine() string {
	instcombine := "instcombine"
	if llvm.VersionMajor >= 18 {
		instcombine += "<no-verify-fixpoint>"
	}
	return instcombine
}

func optimizeInterfaces(mod llvm.Module, config *compileopts.Config) error {
	restoreRoots := suspendIndirectABIRoots(mod)
	defer restoreRoots()

	usage, err := pruneDeadCodeBeforeInterfaceLowering(mod)
	if err != nil {
		return err
	}
	return lowerInterfaces(mod, config, usage.methods)
}

func pruneDeadCodeBeforeInterfaceLowering(mod llvm.Module) (reflectionUsage, error) {
	usage := pruneUnusedReflectMakeFunc(mod)
	options := llvm.NewPassBuilderOptions()
	defer options.Dispose()
	if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, options); err != nil {
		return usage, fmt.Errorf("could not run pre-interface globaldce pass: %w", err)
	}

	return usage, nil
}

func pruneRuntimeStartup(mod llvm.Module) error {
	options := llvm.NewPassBuilderOptions()
	defer options.Dispose()
	if pruneUnusedRuntimeStartup(mod) {
		if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, options); err != nil {
			return fmt.Errorf("could not run post-startup-pruning globaldce pass: %w", err)
		}
	}
	return nil
}

// PrepareRuntimeStartup resolves startup checks before interpreting initializers.
func PrepareRuntimeStartup(mod llvm.Module) error {
	defer exportFunctions(mod, functionsUsedInTransforms).restore()
	options := llvm.NewPassBuilderOptions()
	defer options.Dispose()
	err := mod.RunPasses("globaldce,function-attrs,adce,globaldce", llvm.TargetMachine{}, options)
	if err != nil {
		return fmt.Errorf("could not prepare runtime startup: %w", err)
	}
	return pruneRuntimeStartup(mod)
}

func pruneUnusedRuntimeStartup(mod llvm.Module) bool {
	changed := lowerRuntimeStartupCheck(mod,
		"runtime.gorootEnvEnabled",
		"tinygo.runtime.feature.goroot",
		"runtime.GOROOT")
	return lowerRuntimeStartupCheck(mod,
		"runtime.godebugEnvEnabled",
		"tinygo.runtime.feature.godebug",
		"(*internal/godebug.Setting).Value") || changed
}

func lowerRuntimeStartupCheck(mod llvm.Module, checkName, markerName, featureName string) bool {
	marker := mod.NamedFunction(markerName)
	enabled := !marker.IsNil() && hasUses(marker)
	feature := mod.NamedFunction(featureName)
	enabled = enabled || (!feature.IsNil() && hasUses(feature))

	check := mod.NamedFunction(checkName)
	if check.IsNil() {
		return false
	}

	for _, use := range getUses(check) {
		if use.IsACallInst().IsNil() || use.CalledValue() != check {
			panic("unexpected use of runtime startup check")
		}
		use.ReplaceAllUsesWith(llvm.ConstInt(use.Type(), boolToUint64(enabled), false))
		use.EraseFromParentAsInstruction()
	}
	if hasUses(check) {
		panic("runtime startup check still has uses")
	}
	check.EraseFromParentAsFunction()
	if !marker.IsNil() {
		for _, use := range getUses(marker) {
			if use.IsACallInst().IsNil() || use.CalledValue() != marker {
				panic("unexpected use of runtime feature marker")
			}
			use.EraseFromParentAsInstruction()
		}
		if hasUses(marker) {
			panic("runtime feature marker still has uses")
		}
		marker.EraseFromParentAsFunction()
	}
	return true
}

func boolToUint64(value bool) uint64 {
	if value {
		return 1
	}
	return 0
}

func blockGlobalAllocPromotion(mod llvm.Module) {
	ctx := mod.Context()
	ptrType := llvm.PointerType(ctx.Int8Type(), 0)
	marker := llvm.AddFunction(mod, "tinygo.gc.alloc.marker", llvm.FunctionType(ctx.VoidType(), []llvm.Type{ptrType}, false))
	// GlobalOpt rejects any call use, so the marker does not need to capture
	// the allocation. A capture stops GVN from forwarding stores past calls.
	marker.AddAttributeAtIndex(1, ctx.CreateEnumAttribute(llvm.AttributeKindID(llvmutil.NoCaptureAttrName()), 0))

	builder := mod.NewBuilder()
	defer builder.Dispose()
	var marked bool
	for _, name := range []string{"runtime.alloc", "runtime.alloc_noheap"} {
		alloc := mod.NamedFunction(name)
		for call := range llvmutil.Uses(alloc) {
			if call.IsACallInst().IsNil() || call.CalledValue() != alloc {
				continue
			}
			if isPointerFreeAllocation(call) {
				continue
			}

			// GlobalOpt may otherwise turn this allocation into an untyped
			// global, hiding its pointer fields from makeGCGlobalRoots.
			next := llvm.NextInstruction(call)
			if next.IsNil() {
				continue
			}
			builder.SetInsertPointBefore(next)
			builder.CreateCall(marker.GlobalValueType(), marker, []llvm.Value{call}, "")
			marked = true
		}
	}
	if !marked {
		marker.EraseFromParentAsFunction()
	}
}

func isPointerFreeAllocation(call llvm.Value) bool {
	const noPointerLayout = 3

	layout := call.Operand(1)
	return !layout.IsAConstantExpr().IsNil() &&
		layout.Opcode() == llvm.IntToPtr &&
		!layout.Operand(0).IsAConstantInt().IsNil() &&
		layout.Operand(0).ZExtValue() == noPointerLayout
}

func removeGlobalAllocPromotionMarker(mod llvm.Module) {
	marker := mod.NamedFunction("tinygo.gc.alloc.marker")
	if marker.IsNil() {
		return
	}
	for _, call := range getUses(marker) {
		call.EraseFromParentAsInstruction()
	}
	marker.EraseFromParentAsFunction()
}

// functionsUsedInTransform is a list of function symbols that may be used
// during TinyGo optimization passes so they have to be marked as external
// linkage until all TinyGo passes have finished.
var functionsUsedInTransforms = []string{
	"runtime.alloc",
	"runtime.free",
	"runtime.nilPanic",
}

// linkageSnapshot holds the linkage of functions, so that it can be restored
// after the functions were made external.
type linkageSnapshot map[llvm.Value]llvm.Linkage

// exportFunctions gives the named functions external linkage, so that LLVM
// passes keep them, and returns their previous linkage.
func exportFunctions(mod llvm.Module, names []string) linkageSnapshot {
	snapshot := make(linkageSnapshot, len(names))
	for _, name := range names {
		fn := mod.NamedFunction(name)
		// A declaration is already external, and globaldce may remove it.
		if fn.IsNil() || fn.IsDeclaration() {
			continue
		}
		snapshot[fn] = fn.Linkage()
		fn.SetLinkage(llvm.ExternalLinkage)
	}
	return snapshot
}

// restore gives each function its previous linkage.
func (snapshot linkageSnapshot) restore() {
	for fn, linkage := range snapshot {
		fn.SetLinkage(linkage)
	}
}
