package transform

import (
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

const (
	gcGlobalReader     = "tinygo.gc.global.reader"
	gcGlobalReaderSink = "tinygo.gc.global.sink"
)

// runGlobalOptPasses runs passes that include GlobalOpt, with temporary markers
// for what the GC needs from allocations and globals.
func runGlobalOptPasses(mod llvm.Module, passes string, opts llvm.PassBuilderOptions) error {
	blockGlobalAllocPromotion(mod)
	addGCGlobalReader(mod)
	err := mod.RunPasses(passes, llvm.TargetMachine{}, opts)
	removeGlobalAllocPromotionMarker(mod)
	if removeGCGlobalReader(mod) && err == nil {
		// Remove globals that only the reader still used.
		err = mod.RunPasses("globaldce", llvm.TargetMachine{}, opts)
	}
	return err
}

// addGCGlobalReader adds a function that loads globals like the GC does. Without
// loads, GlobalOpt removes stores of nil but keeps stores of heap pointers.
func addGCGlobalReader(mod llvm.Module) {
	scan := mod.NamedFunction("runtime.gcGlobalRoot")
	if scan.IsNil() || !scan.FirstBasicBlock().IsNil() {
		// The GC does not scan globals.
		return
	}

	var slots []gcGlobalSlot
	for global := range llvmutil.Globals(mod) {
		if global.IsGlobalConstant() || global.Initializer().IsNil() ||
			global.Linkage() != llvm.InternalLinkage ||
			!typeHasPointers(global.GlobalValueType()) {
			continue
		}
		slots = append(slots, clearedGlobalSlots(global)...)
	}
	if len(slots) == 0 {
		return
	}

	ctx := mod.Context()
	fnType := llvm.FunctionType(ctx.VoidType(), nil, false)
	reader := llvm.AddFunction(mod, gcGlobalReader, fnType)
	sinkType := llvm.FunctionType(ctx.VoidType(), nil, true)
	sink := llvm.AddFunction(mod, gcGlobalReaderSink, sinkType)

	builder := mod.NewBuilder()
	defer builder.Dispose()
	builder.SetInsertPointAtEnd(ctx.AddBasicBlock(reader, "entry"))
	values := make([]llvm.Value, len(slots))
	for i, slot := range slots {
		values[i] = builder.CreateLoad(slot.typ, slot.address, "")
	}
	builder.CreateCall(sinkType, sink, values, "")
	builder.CreateRetVoid()
}

// removeGCGlobalReader returns whether there was a reader to remove.
func removeGCGlobalReader(mod llvm.Module) bool {
	reader := mod.NamedFunction(gcGlobalReader)
	if reader.IsNil() {
		return false
	}
	reader.EraseFromParentAsFunction()
	mod.NamedFunction(gcGlobalReaderSink).EraseFromParentAsFunction()
	return true
}

// gcGlobalSlot is a part of a global that is stored to with a single type.
type gcGlobalSlot struct {
	address llvm.Value
	typ     llvm.Type
}

// clearedGlobalSlots returns the slots to load to keep constant stores to global.
// It returns nil unless global has both constant and other stores.
func clearedGlobalSlots(global llvm.Value) []gcGlobalSlot {
	var slots []gcGlobalSlot
	seen := map[gcGlobalSlot]bool{}
	var constant, dynamic bool
	worklist := []llvm.Value{global}
	for len(worklist) != 0 {
		address := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		for user := range llvmutil.Uses(address) {
			switch {
			case !user.IsAGetElementPtrInst().IsNil(),
				!user.IsAConstantExpr().IsNil() && user.Opcode() == llvm.GetElementPtr:
				worklist = append(worklist, user)
			case !user.IsALoadInst().IsNil():
			case !user.IsAStoreInst().IsNil() && user.Operand(0) != address:
				value := user.Operand(0)
				if value.IsConstant() {
					constant = true
				} else {
					dynamic = true
				}
				// Use the address and type of the store, so that GlobalOpt can
				// still split the global.
				slot := gcGlobalSlot{address, value.Type()}
				if address.IsConstant() && typeHasPointers(slot.typ) && !seen[slot] {
					seen[slot] = true
					slots = append(slots, slot)
				}
			case !user.IsAMemSetInst().IsNil():
				constant = true
			default:
				// This may turn into any kind of store after inlining.
				constant = true
				dynamic = true
			}
		}
	}
	if !constant || !dynamic {
		return nil
	}
	if len(slots) == 0 {
		// Only whole or variable parts are stored, so the global is not split.
		slots = append(slots, gcGlobalSlot{global, global.Type()})
	}
	return slots
}
