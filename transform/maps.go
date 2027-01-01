package transform

import (
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// OptimizeMaps eliminates created but unused maps.
//
// In the future, this should statically allocate created but never modified
// maps. This has not yet been implemented, however.
func OptimizeMaps(mod llvm.Module) {
	hashmapMake := mod.NamedFunction("runtime.hashmapMake")
	hashmapMakeGeneric := mod.NamedFunction("runtime.hashmapMakeGeneric")

	hashmapBinarySet := mod.NamedFunction("runtime.hashmapBinarySet")
	hashmapStringSet := mod.NamedFunction("runtime.hashmapStringSet")
	hashmapGenericSet := mod.NamedFunction("runtime.hashmapGenericSet")

	optimizeMapMake := func(makeFunc llvm.Value) {
		if makeFunc.IsNil() {
			return
		}
		for _, makeInst := range getUses(makeFunc) {
			updateInsts := []llvm.Value{}
			unknownUses := false

			for use := range llvmutil.Uses(makeInst) {
				if use := use.IsACallInst(); !use.IsNil() {
					switch use.CalledValue() {
					case hashmapBinarySet, hashmapStringSet, hashmapGenericSet:
						updateInsts = append(updateInsts, use)
					default:
						unknownUses = true
					}
				} else {
					unknownUses = true
				}
			}

			if !unknownUses {
				// This map can be entirely removed, as it is only created
				// but never used.
				for _, inst := range updateInsts {
					inst.EraseFromParentAsInstruction()
				}
				makeInst.EraseFromParentAsInstruction()
			}
		}
	}

	optimizeMapMake(hashmapMake)
	optimizeMapMake(hashmapMakeGeneric)

	// The compiler allocates the header and calls hashmapInit on it.
	hashmapInit := mod.NamedFunction("runtime.hashmapInit")
	if hashmapInit.IsNil() {
		return
	}
	for _, initInst := range getUses(hashmapInit) {
		m := initInst.Operand(0)
		if m.IsACallInst().IsNil() || m.CalledValue().Name() != "runtime.alloc" {
			continue
		}
		removeInsts := []llvm.Value{}
		unknownUses := false
		for use := range llvmutil.Uses(m) {
			if use := use.IsACallInst(); !use.IsNil() {
				switch use.CalledValue() {
				case hashmapBinarySet, hashmapStringSet, hashmapGenericSet:
					if use.Operand(0) == m {
						removeInsts = append(removeInsts, use)
						continue
					}
				case hashmapInit:
					if use == initInst {
						removeInsts = append(removeInsts, use)
						continue
					}
				}
			}
			unknownUses = true
		}
		if !unknownUses {
			for _, inst := range removeInsts {
				inst.EraseFromParentAsInstruction()
			}
			m.EraseFromParentAsInstruction()
		}
	}
}
