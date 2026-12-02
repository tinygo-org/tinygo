package llvmutil

import (
	"testing"

	"tinygo.org/x/go-llvm"
)

func TestRemoveGlobalReferences(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("test")
	defer mod.Dispose()

	fnType := llvm.FunctionType(ctx.VoidType(), nil, false)
	kept := llvm.AddFunction(mod, "kept", fnType)
	kept.SetLinkage(llvm.InternalLinkage)
	shared := llvm.AddFunction(mod, "shared", fnType)
	shared.SetLinkage(llvm.InternalLinkage)
	temporary := llvm.AddFunction(mod, "temporary", fnType)
	temporary.SetLinkage(llvm.InternalLinkage)
	AppendToGlobal(mod, "llvm.used", kept, shared, shared, temporary)
	AppendToGlobal(mod, "temporary.roots", shared, temporary)

	RemoveGlobalReferences(mod, "llvm.used", "temporary.roots")
	options := llvm.NewPassBuilderOptions()
	defer options.Dispose()
	if err := mod.RunPasses("globaldce", llvm.TargetMachine{}, options); err != nil {
		t.Fatal(err)
	}

	if mod.NamedFunction("kept").IsNil() {
		t.Error("permanent root was removed")
	}
	if mod.NamedFunction("shared").IsNil() {
		t.Error("permanent root was removed")
	}
	if !mod.NamedFunction("temporary").IsNil() {
		t.Error("temporary root was retained")
	}
}

func TestAppendToGlobalSection(t *testing.T) {
	ctx := llvm.NewContext()
	defer ctx.Dispose()
	mod := ctx.NewModule("test")
	defer mod.Dispose()

	fnType := llvm.FunctionType(ctx.VoidType(), nil, false)
	fn := llvm.AddFunction(mod, "fn", fnType)
	for _, name := range []string{"llvm.used", "llvm.compiler.used"} {
		AppendToGlobal(mod, name, fn)
		AppendToGlobal(mod, name, fn)
		if section := mod.NamedGlobal(name).Section(); section != "llvm.metadata" {
			t.Errorf("%s has section %q, want llvm.metadata", name, section)
		}
	}

	// Clang emits llvm.used in the llvm.metadata section.
	clangMod := ctx.NewModule("clang")
	keep := llvm.AddGlobal(clangMod, ctx.Int32Type(), "keep")
	keep.SetInitializer(llvm.ConstInt(ctx.Int32Type(), 1, false))
	keep.SetLinkage(llvm.InternalLinkage)
	used := llvm.AddGlobal(clangMod, llvm.ArrayType(keep.Type(), 1), "llvm.used")
	used.SetInitializer(llvm.ConstArray(keep.Type(), []llvm.Value{keep}))
	used.SetLinkage(llvm.AppendingLinkage)
	used.SetSection("llvm.metadata")
	if err := llvm.LinkModules(mod, clangMod); err != nil {
		t.Fatal(err)
	}
}
