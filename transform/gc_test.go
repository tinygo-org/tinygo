package transform_test

import (
	"testing"

	"github.com/tinygo-org/tinygo/transform"
	"tinygo.org/x/go-llvm"
)

func TestMakeGCStackSlots(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/gc-stackslots", func(mod llvm.Module) {
		transform.MakeGCStackSlots(mod)
	})
}

func TestMakeGCGlobalRootsAVR(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/gc-globals-avr", func(mod llvm.Module) {
		transform.MakeGCStackSlots(mod)
	})
}

func TestMakeGCGlobalRootsBitmap(t *testing.T) {
	t.Parallel()
	testTransform(t, "testdata/gc-globals-bitmap", func(mod llvm.Module) {
		transform.MakeGCStackSlots(mod)
	})
}

// TestGCStackSlotCounts checks slot counts without comparing unrelated IR to a golden file.
// See https://github.com/tinygo-org/tinygo/pull/5762#discussion_r4113188988.
func TestGCStackSlotCounts(t *testing.T) {
	t.Parallel()

	want := map[string]int{
		// Only %entry.ptr is live across the allocation.
		"acyclicPhiIntoLoop": 1,
		// %original and %inner.ptr are live across the allocation together.
		"nestedLoopPhis": 2,
		// Each pointer is dead before the next one is created.
		"sharedSlot": 1,
		// Three pointers are live across the last allocation.
		"noSharedSlot": 3,
	}

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	buf, err := llvm.NewMemoryBufferFromFile("testdata/gc-slotcounts.ll")
	if err != nil {
		t.Fatalf("could not read file: %v", err)
	}
	mod, err := ctx.ParseIR(buf)
	if err != nil {
		t.Fatalf("could not load module:\n%v", err)
	}
	defer mod.Dispose()

	transform.MakeGCStackSlots(mod)
	if err := llvm.VerifyModule(mod, llvm.PrintMessageAction); err != nil {
		t.Fatal("IR verification failed")
	}

	for name, want := range want {
		fn := mod.NamedFunction(name)
		if fn.IsNil() {
			t.Errorf("%s: not found in module", name)
			continue
		}
		if got := stackSlotCount(fn); got != want {
			t.Errorf("%s: got %d stack slots, want %d", name, got, want)
		}
	}
}

// stackSlotCount returns the number of pointer slots in the gc.stackobject of
// fn, which is an array of slots. A function without one has no slots.
func stackSlotCount(fn llvm.Value) int {
	entry := fn.EntryBasicBlock()
	for inst := entry.FirstInstruction(); !inst.IsNil(); inst = llvm.NextInstruction(inst) {
		if inst.IsAAllocaInst().IsNil() || inst.Name() != "gc.stackobject" {
			continue
		}
		return inst.AllocatedType().ArrayLength()
	}
	return 0
}
