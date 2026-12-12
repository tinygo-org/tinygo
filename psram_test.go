package main

import (
	"path/filepath"
	"testing"

	"github.com/tinygo-org/tinygo/builder"
	"tinygo.org/x/go-llvm"
)

func TestPSRAMReadback(t *testing.T) {
	t.Parallel()

	options := optionsFromTarget("rp2350b-mini-a", sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "psram-readback.ll")
	if err := Build("testdata/psram-readback.go", out, config); err != nil {
		t.Fatal(err)
	}

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile(out)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Dispose()

	start := mod.NamedGlobal("_spsram")
	if start.IsNil() {
		t.Fatal("missing PSRAM start symbol in optimized IR")
	}
	for _, want := range []uint64{0x5A5A5A5A, 0} {
		if !hasPSRAMReadback(start, want) {
			t.Errorf("optimized IR lacks a volatile store and checked volatile readback of %#08x at _spsram", want)
		}
	}
}

func hasPSRAMReadback(start llvm.Value, want uint64) bool {
	for use := start.FirstUse(); !use.IsNil(); use = use.NextUse() {
		store := use.User()
		if store.IsAStoreInst().IsNil() || !store.IsVolatile() || store.Operand(1) != start || !isPSRAMWord(store.Operand(0), want) {
			continue
		}
		for inst := llvm.NextInstruction(store); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
			if !inst.IsAStoreInst().IsNil() && inst.Operand(1) == start {
				break
			}
			if !inst.IsALoadInst().IsNil() && inst.Operand(0) == start && inst.IsVolatile() && isPSRAMReadbackChecked(inst, want) {
				return true
			}
		}
	}
	return false
}

func isPSRAMReadbackChecked(load llvm.Value, want uint64) bool {
	for use := load.FirstUse(); !use.IsNil(); use = use.NextUse() {
		cmp := use.User()
		if cmp.IsAICmpInst().IsNil() || (cmp.IntPredicate() != llvm.IntEQ && cmp.IntPredicate() != llvm.IntNE) {
			continue
		}
		if !isPSRAMWord(cmp.Operand(0), want) && !isPSRAMWord(cmp.Operand(1), want) {
			continue
		}
		for use := cmp.FirstUse(); !use.IsNil(); use = use.NextUse() {
			branch := use.User()
			if !branch.IsAInstruction().IsNil() && branch.InstructionOpcode() == llvm.Br &&
				branch.SuccessorsCount() == 2 && branch.Successor(0) != branch.Successor(1) {
				return true
			}
		}
	}
	return false
}

func isPSRAMWord(value llvm.Value, want uint64) bool {
	return !value.IsAConstantInt().IsNil() && value.Type().IntTypeWidth() == 32 && value.ZExtValue() == want
}
