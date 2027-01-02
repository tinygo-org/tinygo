package compiler

// This file manages symbols, that is, functions and globals. It reads their
// pragmas, determines the link name, etc.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"github.com/tinygo-org/tinygo/loader"
	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// functionInfo contains some information about a function or method. In
// particular, it contains information obtained from pragmas.
//
// The linkName value contains a valid link name, even if //go:linkname is not
// present.
type functionInfo struct {
	wasmModule    string    // go:wasm-module
	wasmName      string    // wasm-export-name or wasm-import-name in the IR
	wasmExport    string    // go:wasmexport is defined (export is unset, this adds an exported wrapper)
	wasmExportPos token.Pos // position of //go:wasmexport comment
	linkName      string    // go:linkname, go:export - the IR function name
	section       string    // go:section - object file section name
	flags         functionFlags
}

// functionFlags holds the boolean attributes and the inlineType of a function.
type functionFlags uint

const (
	funcExported          functionFlags = 1 << iota // go:export, CGo
	funcInterrupt                                   // go:interrupt
	funcNoBounds                                    // go:nobounds
	funcNoPanicIndex                                // go:nopanic index
	funcNoPanicSlice                                // go:nopanic slice
	funcNoEscape                                    // go:noescape
	funcNoHeap                                      // go:noheap
	funcNoRuntime                                   // go:noruntime
	funcVariadic                                    // go:variadic (CGo only)
	funcWritesConsoleOnly                           // go:attribute writes-console-only
	funcReadsTypeData                               // go:attribute reads-type-data
	funcInlineShift       = iota                    // go:inline, go:noinline
)

const funcInlineMask functionFlags = 0b11 << funcInlineShift

func (info *functionInfo) inline() inlineType {
	return inlineType((info.flags & funcInlineMask) >> funcInlineShift)
}

func (info *functionInfo) setInline(inline inlineType) {
	info.flags = info.flags&^funcInlineMask | functionFlags(inline)<<funcInlineShift
}

func (info *functionInfo) isExported() bool     { return info.flags&funcExported != 0 }
func (info *functionInfo) isInterrupt() bool    { return info.flags&funcInterrupt != 0 }
func (info *functionInfo) isNoBounds() bool     { return info.flags&funcNoBounds != 0 }
func (info *functionInfo) isNoPanicIndex() bool { return info.flags&funcNoPanicIndex != 0 }
func (info *functionInfo) isNoPanicSlice() bool { return info.flags&funcNoPanicSlice != 0 }
func (info *functionInfo) isNoEscape() bool     { return info.flags&funcNoEscape != 0 }
func (info *functionInfo) isNoHeap() bool       { return info.flags&funcNoHeap != 0 }
func (info *functionInfo) isNoRuntime() bool    { return info.flags&funcNoRuntime != 0 }
func (info *functionInfo) isVariadic() bool     { return info.flags&funcVariadic != 0 }

// functionAttributes maps each //go:attribute name to its function flag.
var functionAttributes = map[string]functionFlags{
	"reads-type-data":     funcReadsTypeData,
	"writes-console-only": funcWritesConsoleOnly,
}

type inlineType int

// How much to inline.
const (
	// Default behavior. The compiler decides for itself whether any given
	// function will be inlined. Whether any function is inlined depends on the
	// optimization level.
	inlineDefault inlineType = iota

	// Inline hint, just like the C inline keyword (signalled using
	// //go:inline). The compiler will be more likely to inline this function,
	// but it is not a guarantee.
	inlineHint

	// Don't inline, just like the GCC noinline attribute. Signalled using
	// //go:noinline.
	inlineNone
)

// Values for the allockind attribute. Source:
// https://github.com/llvm/llvm-project/blob/release/16.x/llvm/include/llvm/IR/Attributes.h#L49
const (
	allocKindAlloc = 1 << iota
	allocKindRealloc
	allocKindFree
	allocKindUninitialized
	allocKindZeroed
	allocKindAligned
)

// integerExtension returns the attribute for a small integer in a C function.
// Clang uses the same ones on most architectures.
func (c *context) integerExtension(typ types.Type) string {
	if basic, ok := typ.Underlying().(*types.Basic); ok {
		switch basic.Kind() {
		case types.Bool, types.Uint8, types.Uint16:
			return "zeroext"
		case types.Int8, types.Int16:
			return "signext"
		case types.Int32, types.Uint32:
			// https://github.com/riscv-non-isa/riscv-elf-psabi-doc/blob/master/riscv-cc.adoc#integer-cc
			if c.archFamily() == "riscv64" {
				return "signext"
			}
		}
	}
	return ""
}

// extendCallIntegers keeps integerExtension attributes for values Go passes to C.
// Calls need a copy, as linking can replace the function's attributes.
func (c *context) extendCallIntegers() {
	kinds := []uint{llvm.AttributeKindID("signext"), llvm.AttributeKindID("zeroext")}
	for fn := c.mod.FirstFunction(); !fn.IsNil(); fn = llvm.NextFunction(fn) {
		for i := 0; i <= fn.ParamsCount(); i++ {
			isResult := i == 0
			for _, kind := range kinds {
				attr := fn.GetEnumAttributeAtIndex(i, kind)
				if attr.IsNil() {
					continue
				}
				// Go receives results of declarations and parameters of definitions.
				// JavaScript, and C on some architectures, may not extend those.
				if isResult == fn.IsDeclaration() {
					fn.RemoveEnumAttributeAtIndex(i, kind)
					continue
				}
				for use := fn.FirstUse(); !use.IsNil(); use = use.NextUse() {
					call := use.User()
					if !call.IsACallInst().IsNil() && call.CalledValue() == fn {
						call.AddCallSiteAttribute(i, attr)
					}
				}
			}
		}
	}
}

// getFunction returns the LLVM function for the given *ssa.Function, creating
// it if needed. It can later be filled with context.createFunction().
func (c *context) getFunction(fn *ssa.Function) (llvm.Type, llvm.Value) {
	if methodExpr := c.getMethodExpressionFunction(fn); !methodExpr.IsNil() {
		return methodExpr.GlobalValueType(), methodExpr
	}
	info := c.getFunctionInfo(fn)
	llvmFn := c.mod.NamedFunction(info.linkName)
	if !llvmFn.IsNil() {
		return llvmFn.GlobalValueType(), llvmFn
	}

	abi := c.getFunctionABI(fn.Signature, info.isExported())
	retType := abi.resultType

	var paramInfos []paramInfo
	extensions := map[int]string{} // integerExtension by attribute index
	if abi.indirectResult {
		paramInfos = append(paramInfos, paramInfo{
			llvmType: c.dataPtrType,
			name:     "return",
			elemSize: c.targetData.TypeAllocSize(retType),
		})
		retType = c.void
	}
	for i, param := range getParams(fn.Signature) {
		if abi.params[i].indirect {
			paramInfos = append(paramInfos, paramInfo{
				llvmType: c.dataPtrType,
				name:     param.Name(),
				elemSize: c.targetData.TypeAllocSize(abi.params[i].llvmType),
				flags:    paramIsGoParam | paramIsReadonly | paramIsIndirect,
			})
		} else {
			extensions[len(paramInfos)+1] = c.integerExtension(param.Type())
			paramInfos = append(paramInfos, c.expandDirectFormalParamType(abi.params[i].llvmType, param.Name(), param.Type())...)
		}
	}

	// Add an extra parameter as the function context. This context is used in
	// closures and bound methods, but should be optimized away when not used.
	if !info.isExported() {
		paramInfos = append(paramInfos, paramInfo{llvmType: c.dataPtrType, name: "context", elemSize: 0})
	}

	var paramTypes []llvm.Type
	hasIndirectABI := abi.indirectResult
	for _, info := range paramInfos {
		paramTypes = append(paramTypes, info.llvmType)
		hasIndirectABI = hasIndirectABI || info.flags&paramIsIndirect != 0
	}

	fnType := llvm.FunctionType(retType, paramTypes, info.isVariadic())
	llvmFn = llvm.AddFunction(c.mod, info.linkName, fnType)
	if hasIndirectABI {
		// Argument promotion only rewrites functions whose uses are all direct
		// calls. Keep an address use so LLVM cannot reconstruct the large
		// aggregate signature that this ABI exists to avoid. The optimizer
		// removes this temporary root before its final dead-code elimination.
		llvmutil.AppendToGlobal(c.mod, "llvm.used", llvmFn)
		llvmutil.AppendToGlobal(c.mod, "tinygo.indirect-abi", llvmFn)
	}
	if strings.HasPrefix(c.Triple, "wasm") {
		// C functions without prototypes like this:
		//   void foo();
		// are actually variadic functions. However, it appears that it has been
		// decided in WebAssembly that such prototype-less functions are not
		// allowed in WebAssembly.
		// In C, this can only happen when there are zero parameters, hence this
		// check here. For more information:
		// https://reviews.llvm.org/D48443
		// https://github.com/WebAssembly/tool-conventions/issues/16
		if info.isVariadic() && len(fn.Params) == 0 {
			attr := c.ctx.CreateStringAttribute("no-prototype", "")
			llvmFn.AddFunctionAttr(attr)
		}
	}
	if info.isNoHeap() {
		llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute(llvmutil.NoHeapAttrName, ""))
	}
	if info.flags&funcWritesConsoleOnly != 0 {
		llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute(llvmutil.WritesConsoleOnlyAttrName, ""))
	}
	if info.flags&funcReadsTypeData != 0 {
		llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute(llvmutil.ReadsTypeDataAttrName, ""))
	}
	c.addStandardDeclaredAttributes(llvmFn)
	// LLVM rejects these attributes on some of its intrinsics.
	if info.isExported() && !strings.HasPrefix(info.linkName, "llvm.") {
		if results := fn.Signature.Results(); results.Len() == 1 {
			extensions[0] = c.integerExtension(results.At(0).Type())
		}
		for i, name := range extensions {
			if name != "" {
				llvmFn.AddAttributeAtIndex(i, c.ctx.CreateEnumAttribute(llvm.AttributeKindID(name), 0))
			}
		}
	}

	dereferenceableOrNullKind := llvm.AttributeKindID("dereferenceable_or_null")
	for i, paramInfo := range paramInfos {
		if paramInfo.elemSize != 0 {
			dereferenceableOrNull := c.ctx.CreateEnumAttribute(dereferenceableOrNullKind, paramInfo.elemSize)
			llvmFn.AddAttributeAtIndex(i+1, dereferenceableOrNull)
		}
		if info.isNoEscape() && paramInfo.flags&paramIsGoParam != 0 && paramInfo.llvmType.TypeKind() == llvm.PointerTypeKind {
			// Parameters to functions with a //go:noescape parameter should get
			// the nocapture attribute. However, the context parameter should
			// not.
			// (It may be safe to add the nocapture parameter to the context
			// parameter, but I'd like to stay on the safe side here).
			llvmFn.AddAttributeAtIndex(i+1, c.nocapture)
		}
		if paramInfo.flags&paramIsReadonly != 0 && paramInfo.llvmType.TypeKind() == llvm.PointerTypeKind {
			// Readonly pointer parameters (like strings) benefit from being marked as readonly.
			readonly := c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0)
			llvmFn.AddAttributeAtIndex(i+1, readonly)
		}
		if !info.isExported() && info.wasmExport == "" && paramInfo.maxLen != 0 {
			bits := uint(paramInfo.llvmType.IntTypeWidth())
			if attr := llvmutil.UnsignedRangeAttribute(c.ctx, bits, paramInfo.maxLen); !attr.IsNil() {
				llvmFn.AddAttributeAtIndex(i+1, attr)
			}
		}
	}

	// Set a number of function or parameter attributes, depending on the
	// function. These functions are runtime functions that are known to have
	// certain attributes that might not be inferred by the compiler.
	switch info.linkName {
	case "abort":
		// On *nix systems, the "abort" functuion in libc is used to handle fatal panics.
		// Mark it as noreturn so LLVM can optimize away code.
		llvmFn.AddFunctionAttr(c.ctx.CreateEnumAttribute(llvm.AttributeKindID("noreturn"), 0))
	case "internal/abi.NoEscape":
		llvmFn.AddAttributeAtIndex(1, c.nocapture)
	case "machine.keepAliveNoEscape", "machine.unsafeNoEscape":
		llvmFn.AddAttributeAtIndex(1, c.nocapture)
	case "runtime.alloc", "runtime.alloc_noheap", "runtime.alloc_zero":
		// Tell the optimizer that runtime.alloc is an allocator, meaning that it
		// returns values that are never null and never alias to an existing value.
		for _, attrName := range []string{"noalias", "nonnull"} {
			llvmFn.AddAttributeAtIndex(0, c.ctx.CreateEnumAttribute(llvm.AttributeKindID(attrName), 0))
		}
		// Add attributes to signal to LLVM that this is an allocator function.
		// This enables a number of optimizations.
		llvmFn.AddFunctionAttr(c.ctx.CreateEnumAttribute(llvm.AttributeKindID("allockind"), allocKindAlloc|allocKindZeroed))
		llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute("alloc-family", "runtime.alloc"))
		// Use a special value to indicate the first parameter:
		// > allocsize has two integer arguments, but because they're both 32 bits, we can
		// > pack them into one 64-bit value, at the cost of making said value
		// > nonsensical.
		// >
		// > In order to do this, we need to reserve one value of the second (optional)
		// > allocsize argument to signify "not present."
		llvmFn.AddFunctionAttr(c.ctx.CreateEnumAttribute(llvm.AttributeKindID("allocsize"), 0x0000_0000_ffff_ffff))
	case "runtime.sliceAppend":
		// srcLen, srcCap and elemsLen are lengths and capacities of Go slices.
		c.addLengthRange(llvmFn, 3, 4, 5)
		// Appending a slice will only read the to-be-appended slice, it won't
		// be modified.
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
		llvmFn.AddAttributeAtIndex(2, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
	case "runtime.sliceGrow":
		// oldLen and oldCap are the length and capacity of a Go slice.
		// Callers do not check newCap for overflow.
		c.addLengthRange(llvmFn, 2, 3)
	case "runtime.stringFromBytes":
		c.addLengthRange(llvmFn, 2, 3)
		llvmFn.AddAttributeAtIndex(1, c.nocapture)
		llvmFn.AddAttributeAtIndex(1, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
	case "runtime.stringFromRunes":
		llvmFn.AddAttributeAtIndex(1, c.nocapture)
		llvmFn.AddAttributeAtIndex(1, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
	case "runtime.interfaceEqual":
		// Interface comparisons do not capture or modify their args.
		readonly := c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0)
		for i := 1; i <= 4; i++ {
			llvmFn.AddAttributeAtIndex(i, c.nocapture)
			llvmFn.AddAttributeAtIndex(i, readonly)
		}
	case "runtime.hashmapSet":
		// The key (param 2) and value (param 3) pointers are only read via
		// memcpy/hash/equal and are never captured. The indirect calls
		// through m.keyHash and m.keyEqual function pointers prevent LLVM's
		// functionattrs pass from inferring this automatically.
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
		llvmFn.AddAttributeAtIndex(3, c.nocapture)
	case "runtime.hashmapStringGet":
		// The map (param 1) and key data (param 2) are only read, and never
		// captured. Only the value (param 4) is written. The key comparison is
		// an indirect call to hashmapStringEqual, so LLVM cannot see this.
		for _, index := range []int{1, 2} {
			llvmFn.AddAttributeAtIndex(index, c.nocapture)
			llvmFn.AddAttributeAtIndex(index, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
		}
		llvmFn.AddAttributeAtIndex(4, c.nocapture)
		llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute(llvmutil.WritesArgsOnlyAttrName, ""))
	case "runtime.hashmapGet":
		// The key (param 2) is read-only and never captured.
		// The value (param 3) is written to (receives the result) but never captured.
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
		llvmFn.AddAttributeAtIndex(3, c.nocapture)
	case "runtime.hashmapDelete":
		// The key (param 2) is read-only and never captured.
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
	case "runtime.hashmapBinarySet", "runtime.hashmapGenericSet":
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
		llvmFn.AddAttributeAtIndex(3, c.nocapture)
	case "runtime.hashmapStringSet":
		llvmFn.AddAttributeAtIndex(4, c.nocapture)
	case "runtime.hashmapBinaryGet", "runtime.hashmapGenericGet":
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
		llvmFn.AddAttributeAtIndex(3, c.nocapture)
	case "runtime.hashmapBinaryDelete", "runtime.hashmapGenericDelete":
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
	case "runtime.chanTrySend", "runtime.chanTryRecv":
		llvmFn.AddAttributeAtIndex(2, c.nocapture)
	case "runtime.trackPointer":
		// This function is necessary for tracking pointers on the stack in a
		// portable way (see gc_stack_portable.go). Indicate to the optimizer
		// that the only thing we'll do is read the pointer.
		llvmFn.AddAttributeAtIndex(1, c.nocapture)
		llvmFn.AddAttributeAtIndex(1, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
	case "__mulsi3":
		if strings.Split(c.Triple, "-")[0] == "avr" {
			// This is a compiler-rt/libgcc function that is currently
			// implemented in Go. It needs to be made available to the linker
			// and the best way to do that is llvm.compiler.used.
			// I considered adding a pragma for this, but the LLVM language
			// reference explicitly says that this feature should not be exposed
			// to source languages:
			// > This is a rare construct that should only be used in rare
			// > circumstances, and should not be exposed to source languages.
			llvmutil.AppendToGlobal(c.mod, "llvm.compiler.used", llvmFn)
		}
	case "GetModuleHandleExA", "GetProcAddress", "GetSystemInfo", "GetSystemTimeAsFileTime", "LoadLibraryExW", "QueryPerformanceCounter", "QueryPerformanceFrequency", "QueryUnbiasedInterruptTime", "SetEnvironmentVariableA", "Sleep", "SystemFunction036", "VirtualAlloc":
		// On Windows we need to use a special calling convention for some
		// external calls.
		if c.GOOS == "windows" && c.GOARCH == "386" {
			llvmFn.SetFunctionCallConv(llvm.X86StdcallCallConv)
		}
	}

	// External/exported functions may not retain pointer values.
	// https://golang.org/cmd/cgo/#hdr-Passing_pointers
	if info.isExported() {
		wasmImport := c.archFamily() == "wasm32" && len(fn.Blocks) == 0
		if wasmImport {
			// We need to add the wasm-import-module and the wasm-import-name
			// attributes.
			if info.wasmModule != "" {
				llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute("wasm-import-module", info.wasmModule))
			}

			llvmFn.AddFunctionAttr(c.ctx.CreateStringAttribute("wasm-import-name", info.wasmName))
		}
		// captures(none) states that the function does not keep a copy of the
		// pointer and does not return it. The cgo pointer rules permit a C
		// function to return a pointer argument, for example strchr, or to
		// store it through another pointer argument, for example the endptr
		// of strtol. With captures(none), OptimizeAllocs can incorrectly move
		// the object to the stack.
		mayCaptureParam := false
		if len(fn.Blocks) == 0 {
			pointerParams := 0
			for _, typ := range paramTypes {
				if typ.TypeKind() == llvm.PointerTypeKind {
					pointerParams++
				}
			}
			canStorePointer := false
			for _, param := range getParams(fn.Signature) {
				canStorePointer = canStorePointer || c.pointsToPointers(param.Type())
			}
			mayCaptureParam = typeHasPointers(fnType.ReturnType()) || pointerParams >= 2 && canStorePointer
		}
		for i, typ := range paramTypes {
			if wasmImport {
				// A host call may write pointers into its arguments back to
				// guest memory, like WASI args_get does.
				break
			}
			if typ.TypeKind() == llvm.PointerTypeKind && !mayCaptureParam {
				llvmFn.AddAttributeAtIndex(i+1, c.nocapture)
			}
		}
	}

	// Build the function if needed.
	c.maybeCreateSyntheticFunction(fn, llvmFn)

	return fnType, llvmFn
}

// pointsToPointers returns whether a value of this type points to memory that
// can hold a pointer, so that C code could store a pointer argument there.
func (c *context) pointsToPointers(t types.Type) bool {
	switch t := t.Underlying().(type) {
	case *types.Basic:
		return t.Kind() == types.UnsafePointer
	case *types.Pointer:
		return typeHasPointers(c.getLLVMType(t.Elem()))
	case *types.Struct:
		for field := range t.Fields() {
			if c.pointsToPointers(field.Type()) {
				return true
			}
		}
	case *types.Array:
		return c.pointsToPointers(t.Elem())
	}
	return false
}

// If this is a synthetic function (such as a generic function or a wrapper),
// create it now.
func (c *context) maybeCreateSyntheticFunction(fn *ssa.Function, llvmFn llvm.Value) {
	// Synthetic functions are functions that do not appear in the source code,
	// they are artificially constructed. Usually they are wrapper functions
	// that are not referenced anywhere except in a SSA call instruction so
	// should be created right away.
	// The exception is the package initializer, which does appear in the
	// *ssa.Package members and so shouldn't be created here.
	if fn.Synthetic != "" && fn.Synthetic != "package initializer" && fn.Synthetic != "generic function" && fn.Synthetic != "range-over-func yield" {
		if origin := fn.Origin(); origin != nil && origin.RelString(nil) == "internal/abi.Escape" {
			// This is a special implementation or internal/abi.Escape, which
			// can only really be implemented in the compiler.
			// For simplicity we'll only implement pointer parameters for now.
			if _, ok := fn.Params[0].Type().Underlying().(*types.Pointer); ok {
				irbuilder := c.mod.NewBuilder()
				defer irbuilder.Dispose()
				b := newBuilder(c, irbuilder, fn)
				b.createAbiEscapeImpl()
				llvmFn.SetLinkage(llvm.LinkOnceODRLinkage)
				llvmFn.SetUnnamedAddr(true)
			}
			// If the parameter is not of a pointer type, it will be left
			// unimplemented. This will result in a linker error if the function
			// is really called, making it clear it needs to be implemented.
			return
		}
		if len(fn.Blocks) == 0 {
			c.addError(fn.Pos(), "missing function body")
			return
		}
		c.registerMethodLocalTypes(fn)
		irbuilder := c.mod.NewBuilder()
		b := newBuilder(c, irbuilder, fn)
		b.createFunction()
		irbuilder.Dispose()
		llvmFn.SetLinkage(llvm.LinkOnceODRLinkage)
		llvmFn.SetUnnamedAddr(true)
	}
}

// addLengthRange sets the range of each integer parameter at indexes to the
// range of a Go length.
func (c *context) addLengthRange(llvmFn llvm.Value, indexes ...int) {
	for _, index := range indexes {
		t := llvmFn.Param(index - 1).Type()
		if t.TypeKind() != llvm.IntegerTypeKind {
			continue
		}
		if attr := llvmutil.UnsignedRangeAttribute(c.ctx, uint(t.IntTypeWidth()), c.maxLen); !attr.IsNil() {
			llvmFn.AddAttributeAtIndex(index, attr)
		}
	}
}

// getFunctionInfo returns information about a function that is not directly
// present in *ssa.Function, such as the link name and whether it should be
// exported.
func (c *context) getFunctionInfo(f *ssa.Function) *functionInfo {
	if info, ok := c.functionInfos[f]; ok {
		return info
	}
	info := &functionInfo{
		// Pick the default linkName.
		linkName: c.canonicalFunctionName(f),
	}

	// Check for a few runtime functions that are treated specially.
	if info.linkName == "runtime.wasmEntryReactor" && c.BuildMode == "c-shared" {
		info.linkName = "_initialize"
		info.wasmName = "_initialize"
		info.flags |= funcExported
	}
	if info.linkName == "runtime.wasmEntryCommand" && c.BuildMode == "default" {
		info.linkName = "_start"
		info.wasmName = "_start"
		info.flags |= funcExported
	}
	if info.linkName == "runtime.wasmEntryLegacy" && c.BuildMode == "wasi-legacy" {
		info.linkName = "_start"
		info.wasmName = "_start"
		info.flags |= funcExported
	}

	// Check for //go: pragmas, which may change the link name (among others).
	c.parsePragmas(info, f)

	c.functionInfos[f] = info
	return info
}

func (c *context) canonicalFunctionName(f *ssa.Function) string {
	typeArgs := f.TypeArgs()
	name := f.RelString(nil)
	if len(typeArgs) != 0 {
		parts := make([]string, len(typeArgs))
		for i, ta := range typeArgs {
			parts[i], _ = c.getTypeCodeName(ta)
		}
		args := "[" + strings.Join(parts, ",") + "]"
		if origin := f.Origin(); origin != nil {
			name = origin.RelString(nil) + args
		} else {
			name = c.genericMethodWrapperName(f, args)
		}
	} else if recv := f.Signature.Recv(); recv != nil && f.Synthetic != "" {
		t := types.Unalias(recv.Type())
		if ptr, ok := t.(*types.Pointer); ok {
			t = types.Unalias(ptr.Elem())
		}
		if named, ok := t.(*types.Named); ok {
			receiver, isLocal := c.getTypeCodeName(recv.Type())
			if isLocal || named.TypeArgs().Len() != 0 {
				name = "(" + receiver + ")." + f.Name()
			}
		}
	}
	return name + methodPackageQualifier(f)
}

// genericMethodWrapperName names a $bound or $thunk wrapper of a generic
// method instance, which has type arguments but no origin function.
func (c *context) genericMethodWrapperName(f *ssa.Function, args string) string {
	var recv types.Type
	var suffix string
	switch {
	case strings.HasSuffix(f.Name(), "$bound"):
		recv, suffix = f.FreeVars[0].Type(), "$bound"
	case strings.HasSuffix(f.Name(), "$thunk"):
		recv, suffix = f.Signature.Params().At(0).Type(), "$thunk"
	default:
		return f.RelString(nil)
	}
	receiver, _ := c.getTypeCodeName(recv)
	return "(" + receiver + ")." + f.Object().Name() + args + suffix
}

// methodPackageQualifier adds the declaring package to an unexported method
// promoted from another package, since RelString names it like the type's own.
func methodPackageQualifier(f *ssa.Function) string {
	recv := f.Signature.Recv()
	if recv == nil {
		return ""
	}
	obj, ok := f.Object().(*types.Func)
	if !ok || obj == nil || obj.Exported() || obj.Pkg() == nil {
		return ""
	}
	t := recv.Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() == obj.Pkg().Path() {
		return ""
	}
	return "$" + obj.Pkg().Path()
}

// parsePragmas is used by getFunctionInfo to parse function pragmas such as
// //export or //go:noinline.
func (c *context) parsePragmas(info *functionInfo, f *ssa.Function) {
	syntax := f.Syntax()
	if f.Origin() != nil {
		syntax = f.Origin().Syntax()
	}
	if syntax == nil {
		return
	}
	decl, _ := syntax.(*ast.FuncDecl)
	hasBody := decl != nil && decl.Body != nil

	// Read all pragmas of this function.
	var pragmas []*ast.Comment
	hasWasmExport := false
	if decl != nil && decl.Doc != nil {
		for _, comment := range decl.Doc.List {
			text := comment.Text
			if strings.HasPrefix(text, "//go:") || strings.HasPrefix(text, "//export ") {
				pragmas = append(pragmas, comment)
				if strings.HasPrefix(comment.Text, "//go:wasmexport ") {
					hasWasmExport = true
				}
			}
		}
	}

	// Also scan file-level //go:linkname directives. These appear as
	// free-standing comments in *ast.File.Comments (not attached to any
	// declaration), and are used by modern golang.org/x/sys/unix and others.
	// Function-attached directives (above) take precedence — we only add
	// file-level ones if no doc-comment linkname was found for this function.
	//
	// TODO: the hasUnsafeImport gate enforced downstream (see the
	// //go:linkname case below) is package-level. gc enforces it per
	// file, on the file containing the directive. For file-level
	// linknames this is more important than for function-attached ones,
	// because the directive can live in a file separate from the
	// function. A stricter implementation would check whether the file
	// returned by fileForFunc imports "unsafe", not whether any file in
	// the package does.
	hasFunctionLinkname := false
	for _, comment := range pragmas {
		if strings.HasPrefix(comment.Text, "//go:linkname ") {
			parts := strings.Fields(comment.Text)
			if len(parts) == 3 && parts[1] == f.Name() {
				hasFunctionLinkname = true
				break
			}
		}
	}
	if !hasFunctionLinkname {
		if file := c.fileForFunc(f); file != nil {
			pragmas = append(pragmas, c.linknamesInFile(file)[f.Name()]...)
		}
	}

	// Parse each pragma.
	for _, comment := range pragmas {
		parts := strings.Fields(comment.Text)
		if flagPragmas[parts[0]] && len(parts) != 1 {
			c.addPragmaError(comment, parts[0]+" does not accept parameters")
			continue
		}
		switch pragma := parts[0]; pragma {
		case "//export", "//go:export":
			if len(parts) != 2 {
				continue
			}
			if hasWasmExport {
				// //go:wasmexport overrides //export.
				continue
			}

			info.linkName = parts[1]
			if info.linkName == "llvm.returnaddress" && llvm.VersionMajor >= 23 {
				// LLVM 23 requires the pointer-type suffix on this
				// intrinsic's mangled name.
				info.linkName = "llvm.returnaddress.p0"
			}
			if info.linkName == "llvm.stacksave.p0" && llvm.VersionMajor < 18 {
				// LLVM 17 and below have no pointer-type suffix on this
				// intrinsic's mangled name.
				info.linkName = "llvm.stacksave"
			}
			info.wasmName = info.linkName
			info.flags |= funcExported
		case "//go:interrupt":
			if c.checkDefinition(hasBody, comment, pragma) && c.checkUnsafe(f.Pkg, comment, pragma) {
				info.flags |= funcInterrupt
			}
		case "//go:wasm-module":
			// Alternative comment for setting the import module.
			// This is deprecated, use //go:wasmimport instead.
			if len(parts) != 2 {
				continue
			}
			info.wasmModule = parts[1]
		case "//go:wasmimport":
			// Import a WebAssembly function, for example a WASI function.
			// Original proposal: https://github.com/golang/go/issues/38248
			// Allow globally: https://github.com/golang/go/issues/59149
			if len(parts) != 3 {
				continue
			}
			if hasBody {
				c.addError(f.Pos(), "can only use //go:wasmimport on declarations")
				continue
			}
			c.checkWasmImportExport(f, comment.Text)
			info.flags |= funcExported
			info.wasmModule = parts[1]
			info.wasmName = parts[2]
		case "//go:wasmexport":
			if !hasBody {
				c.addError(f.Pos(), "can only use //go:wasmexport on definitions")
				continue
			}
			if len(parts) != 2 {
				c.addError(f.Pos(), fmt.Sprintf("expected one parameter to //go:wasmexport, not %d", len(parts)-1))
				continue
			}
			name := parts[1]
			if name == "_start" || name == "_initialize" {
				c.addError(f.Pos(), fmt.Sprintf("//go:wasmexport does not allow %#v", name))
				continue
			}
			if c.BuildMode != "c-shared" && f.RelString(nil) == "main.main" {
				c.addError(f.Pos(), fmt.Sprintf("//go:wasmexport does not allow main.main to be exported with -buildmode=%s", c.BuildMode))
				continue
			}
			if c.archFamily() != "wasm32" {
				c.addError(f.Pos(), "//go:wasmexport is only supported on wasm")
			}
			c.checkWasmImportExport(f, comment.Text)
			info.wasmExport = name
			info.wasmExportPos = comment.Slash
		case "//go:inline":
			if c.checkDefinition(hasBody, comment, pragma) {
				info.setInline(inlineHint)
			}
		case "//go:noinline":
			info.setInline(inlineNone)
		case "//go:linkname", "//go:linknamestd":
			if len(parts) != 3 || parts[1] != f.Name() {
				continue
			}
			// Only enable go:linkname when the package imports "unsafe".
			// This is a slightly looser requirement than what gc uses: gc
			// requires the file to import "unsafe", not the package as a
			// whole.
			if slices.Contains(f.Pkg.Pkg.Imports(), types.Unsafe) {
				info.linkName = parts[2]
			}
		case "//go:section":
			// Only enable go:section when the package imports "unsafe".
			// go:section also implies go:noinline since inlining could
			// move the code to a different section than that requested.
			if len(parts) != 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected one parameter to //go:section, not %d", len(parts)-1))
				continue
			}
			if c.checkDefinition(hasBody, comment, pragma) && c.checkUnsafe(f.Pkg, comment, pragma) {
				info.section = parts[1]
				info.setInline(inlineNone)
			}
		case "//go:nobounds":
			// Skip bounds checking in this function. Useful for some
			// runtime functions.
			// This is somewhat dangerous and thus only imported in packages
			// that import unsafe.
			if c.checkDefinition(hasBody, comment, pragma) && c.checkUnsafe(f.Pkg, comment, pragma) {
				info.flags |= funcNoBounds
			}
		case "//go:nopanic":
			// The optimizer must prove the checks of the given kinds.
			// transform.CheckNoPanic reports each check that it does not prove.
			if len(parts) != 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected one parameter to //go:nopanic, not %d", len(parts)-1))
				continue
			}
			if !c.checkDefinition(hasBody, comment, pragma) {
				continue
			}
			for kind := range strings.SplitSeq(parts[1], ",") {
				switch kind {
				case "index":
					info.flags |= funcNoPanicIndex
				case "slice":
					info.flags |= funcNoPanicSlice
				default:
					c.addPragmaError(comment, fmt.Sprintf("unknown //go:nopanic kind %q", kind))
				}
			}
		case "//go:noescape":
			// Don't let pointer parameters escape.
			// Following the upstream Go implementation, we only do this for
			// declarations, not definitions.
			if hasBody {
				c.addPragmaError(comment, "can only use //go:noescape on declarations")
				continue
			}
			info.flags |= funcNoEscape
		case "//go:noheap":
			// Ensure this function does not allocate on the heap.
			if c.checkDefinition(hasBody, comment, pragma) {
				info.flags |= funcNoHeap
			}
		case "//go:noruntime":
			if c.checkDefinition(hasBody, comment, pragma) {
				info.flags |= funcNoRuntime
			}
		case "//go:attribute":
			if len(parts) != 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected one parameter to //go:attribute, not %d", len(parts)-1))
				continue
			}
			flag, ok := functionAttributes[parts[1]]
			if !ok {
				c.addPragmaError(comment, "unknown //go:attribute "+parts[1])
				continue
			}
			if c.checkDefinition(hasBody, comment, pragma) && c.checkUnsafe(f.Pkg, comment, pragma) {
				info.flags |= flag
			}
		case "//go:variadic":
			// The //go:variadic pragma is emitted by the CGo preprocessing
			// pass for C variadic functions. This includes both explicit
			// (with ...) and implicit (no parameters in signature)
			// functions.
			if strings.HasPrefix(f.Name(), "_Cgo_") {
				// This prefix was created as a result of CGo preprocessing.
				info.flags |= funcVariadic
			}
		}
	}

	if c.Nobounds {
		info.flags |= funcNoBounds
	}
}

// flagPragmas are the function pragmas that do not accept parameters.
var flagPragmas = map[string]bool{
	"//go:inline":    true,
	"//go:interrupt": true,
	"//go:nobounds":  true,
	"//go:noescape":  true,
	"//go:noheap":    true,
	"//go:noinline":  true,
	"//go:noruntime": true,
	"//go:variadic":  true,
}

// addPragmaError reports an error once per pragma, even when each generic
// instantiation parses the same pragma.
func (c *context) addPragmaError(comment *ast.Comment, msg string) {
	if c.pragmaErrors[comment] {
		return
	}
	c.pragmaErrors[comment] = true
	c.addError(comment.Slash, msg)
}

// checkDefinition reports an error if the pragma is not on a function
// definition.
func (c *context) checkDefinition(hasBody bool, comment *ast.Comment, pragma string) bool {
	if !hasBody {
		c.addPragmaError(comment, "can only use "+pragma+" on definitions")
		return false
	}
	return true
}

// checkUnsafe reports an error if the package does not import unsafe.
func (c *context) checkUnsafe(pkg *ssa.Package, comment *ast.Comment, pragma string) bool {
	if !slices.Contains(pkg.Pkg.Imports(), types.Unsafe) {
		c.addPragmaError(comment, "can only use "+pragma+" in packages that import unsafe")
		return false
	}
	return true
}

// Check whether this function can be used in //go:wasmimport or
// //go:wasmexport. It will add an error if this is not the case.
//
// The list of allowed types is based on this proposal:
// https://github.com/golang/go/issues/59149
func (c *context) checkWasmImportExport(f *ssa.Function, pragma string) {
	if c.pkg.Path() == "runtime" || c.pkg.Path() == "syscall/js" || c.pkg.Path() == "syscall" || c.pkg.Path() == "crypto/internal/sysrand" {
		// The runtime is a special case. Allow all kinds of parameters
		// (importantly, including pointers).
		return
	}
	if f.Signature.Results().Len() > 1 {
		c.addError(f.Signature.Results().At(1).Pos(), fmt.Sprintf("%s: too many return values", pragma))
	} else if f.Signature.Results().Len() == 1 {
		result := f.Signature.Results().At(0)
		if !c.isValidWasmType(result.Type(), siteResult) {
			c.addError(result.Pos(), fmt.Sprintf("%s: unsupported result type %s", pragma, result.Type().String()))
		}
	}
	for _, param := range f.Params {
		// Check whether the type is allowed.
		// Only a very limited number of types can be mapped to WebAssembly.
		if !c.isValidWasmType(param.Type(), siteParam) {
			c.addError(param.Pos(), fmt.Sprintf("%s: unsupported parameter type %s", pragma, param.Type().String()))
		}
	}
}

// Check whether the type maps directly to a WebAssembly type.
//
// This reflects the relaxed type restrictions proposed here (except for structs.HostLayout):
// https://github.com/golang/go/issues/66984
//
// This previously reflected the additional restrictions documented here:
// https://github.com/golang/go/issues/59149
func (c *context) isValidWasmType(typ types.Type, site wasmSite) bool {
	return c.isValidWasmTypeRec(typ, site, map[*types.Named]bool{})
}

// isValidWasmTypeRec is isValidWasmType with the set of named types being
// checked. A type that refers to itself is valid if the rest of it is.
func (c *context) isValidWasmTypeRec(typ types.Type, site wasmSite, visiting map[*types.Named]bool) bool {
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		if visiting[named] {
			return true
		}
		visiting[named] = true
		defer delete(visiting, named)
	}
	switch typ := typ.Underlying().(type) {
	case *types.Basic:
		switch typ.Kind() {
		case types.Bool:
			return true
		case types.Int8, types.Uint8, types.Int16, types.Uint16:
			return site == siteIndirect
		case types.Int32, types.Uint32, types.Int64, types.Uint64:
			return true
		case types.Float32, types.Float64:
			return true
		case types.Uintptr, types.UnsafePointer:
			return true
		case types.String:
			// string flattens to two values, so disallowed as a result
			return site == siteParam || site == siteIndirect
		}
	case *types.Array:
		return site == siteIndirect && c.isValidWasmTypeRec(typ.Elem(), siteIndirect, visiting)
	case *types.Struct:
		if site != siteIndirect {
			return false
		}
		// Structs with no fields do not need structs.HostLayout
		if typ.NumFields() == 0 {
			return true
		}
		hasHostLayout := true // default to true before detecting Go version
		// (*types.Package).GoVersion added in go1.21
		if gv, ok := any(c.pkg).(interface{ GoVersion() string }); ok {
			if goenv.Compare(gv.GoVersion(), "go1.23") >= 0 {
				hasHostLayout = false // package structs added in go1.23
			}
		}
		for field := range typ.Fields() {
			ftyp := field.Type()
			if types.Unalias(ftyp).String() == "structs.HostLayout" {
				hasHostLayout = true
				continue
			}
			if !c.isValidWasmTypeRec(ftyp, siteIndirect, visiting) {
				return false
			}
		}
		return hasHostLayout
	case *types.Pointer:
		return c.isValidWasmTypeRec(typ.Elem(), siteIndirect, visiting)
	}
	return false
}

type wasmSite int

const (
	siteParam wasmSite = iota
	siteResult
	siteIndirect // pointer or field
)

// getParams iterates over the function parameters, including the receiver at
// the start. This is an alternative to the Params member of *ssa.Function, which
// is not yet populated when the package has not yet been built.
func getParams(sig *types.Signature) iter.Seq2[int, *types.Var] {
	return func(yield func(int, *types.Var) bool) {
		i := 0
		if recv := sig.Recv(); recv != nil {
			if !yield(i, recv) {
				return
			}
			i++
		}
		for v := range sig.Params().Variables() {
			if !yield(i, v) {
				return
			}
			i++
		}
	}
}

// addStandardDeclaredAttributes adds attributes that are set for any function,
// whether declared or defined.
func (c *context) addStandardDeclaredAttributes(llvmFn llvm.Value) {
	c.standardAttrs.ApplyDeclared(llvmFn)
}

// addStandardDefinedAttributes adds the set of attributes that are added to
// every function defined by TinyGo (even thunks/wrappers). It does not set
// attributes only set for declared functions, use addStandardDeclaredAttributes
// for this.
func (c *context) addStandardDefinedAttributes(llvmFn llvm.Value) {
	c.standardAttrs.ApplyDefined(llvmFn)
}

// addStandardAttributes adds all attributes added to defined functions.
func (c *context) addStandardAttributes(llvmFn llvm.Value) {
	c.standardAttrs.Apply(llvmFn)
}

// globalInfo contains some information about a specific global. By default,
// linkName is equal to .RelString(nil) on a global and extern is false, but for
// some symbols this is different (due to //go:extern for example).
type globalInfo struct {
	linkName string // go:extern, go:linkname
	extern   bool   // go:extern
	align    int    // go:align
	section  string // go:section
}

// fileForFunc returns the *ast.File that contains the declaration of f, or
// nil if it cannot be determined. File-level pragmas are only consulted for
// functions in the package currently being compiled — functions imported from
// other packages have their file-level pragmas processed when those packages
// are compiled.
func (c *context) fileForFunc(f *ssa.Function) *ast.File {
	if c.loaderPkg == nil || f.Pkg == nil || f.Pkg.Pkg != c.loaderPkg.Pkg {
		return nil
	}
	syntax := f.Syntax()
	if f.Origin() != nil {
		syntax = f.Origin().Syntax()
	}
	if syntax == nil {
		return nil
	}
	pos := syntax.Pos()
	if !pos.IsValid() {
		return nil
	}
	for _, file := range c.loaderPkg.Files {
		if file.FileStart <= pos && pos < file.FileEnd {
			return file
		}
	}
	return nil
}

// linknamesInFile returns the //go:linkname directives in file, indexed by the
// local name.
func (c *context) linknamesInFile(file *ast.File) map[string][]*ast.Comment {
	if linknames, ok := c.fileLinknames[file]; ok {
		return linknames
	}
	linknames := make(map[string][]*ast.Comment)
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if !strings.HasPrefix(comment.Text, "//go:linkname ") {
				continue
			}
			if parts := strings.Fields(comment.Text); len(parts) == 3 {
				linknames[parts[1]] = append(linknames[parts[1]], comment)
			}
		}
	}
	c.fileLinknames[file] = linknames
	return linknames
}

// loadASTComments loads comments from the AST that cannot be read on demand
// while compiling a function, for use later in the program. This covers doc
// comments on globals (required for //go:extern pragmas) and free-standing
// file-level //go:cgo_import_dynamic directives, which are not attached to any
// declaration and apply to the whole package.
func (c *context) loadASTComments(pkg *loader.Package) {
	for _, file := range pkg.Files {
		// Collect //go:cgo_import_dynamic local [remote ["library"]] directives.
		// The remote symbol defaults to local. The library operand is ignored.
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if !strings.HasPrefix(comment.Text, "//go:cgo_import_dynamic") {
					continue
				}
				parts := strings.Fields(comment.Text)
				if len(parts) < 2 || parts[0] != "//go:cgo_import_dynamic" {
					continue
				}
				// Accept a directive only in column 1. The gc compiler also
				// accepts an indented directive on a line of its own.
				if c.program.Fset.Position(comment.Slash).Column != 1 {
					continue
				}
				local, remote := parts[1], parts[1]
				if len(parts) >= 3 {
					remote = parts[2]
				}
				c.cgoImportDynamic[local] = remote
			}
		}

		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				switch decl.Tok {
				case token.VAR:
					if len(decl.Specs) != 1 {
						continue
					}
					for _, spec := range decl.Specs {
						switch spec := spec.(type) {
						case *ast.ValueSpec: // decl.Tok == token.VAR
							for _, name := range spec.Names {
								id := pkg.Pkg.Path() + "." + name.Name
								c.astComments[id] = astGlobalInfo{
									doc:            decl.Doc,
									hasInitializer: len(spec.Values) != 0,
								}
							}
						}
					}
				}
			}
		}
	}
}

// getGlobal returns a LLVM IR global value for a Go SSA global. It is added to
// the LLVM IR if it has not been added already.
func (c *context) getGlobal(g *ssa.Global) llvm.Value {
	info := c.getGlobalInfo(g)
	llvmGlobal := c.mod.NamedGlobal(info.linkName)
	if llvmGlobal.IsNil() {
		typ := g.Type().(*types.Pointer).Elem()
		llvmType := c.getLLVMType(typ)
		llvmGlobal = llvm.AddGlobal(c.mod, llvmType, info.linkName)

		// Set alignment from the //go:align comment.
		alignment := max(info.align, c.targetData.ABITypeAlignment(llvmType))
		if alignment <= 0 || alignment&(alignment-1) != 0 {
			// Check for power-of-two (or 0).
			// See: https://stackoverflow.com/a/108360
			c.addError(g.Pos(), "global variable alignment must be a positive power of two")
		} else {
			// Set the alignment only when it is a power of two.
			llvmGlobal.SetAlignment(alignment)
		}

		if c.Debug && !info.extern {
			// Add debug info.
			pos := c.program.Fset.Position(g.Pos())
			diglobal := c.dibuilder.CreateGlobalVariableExpression(c.difiles[pos.Filename], llvm.DIGlobalVariableExpression{
				Name:        g.RelString(nil),
				LinkageName: info.linkName,
				File:        c.getDIFile(pos.Filename),
				Line:        pos.Line,
				Type:        c.getDIType(typ),
				LocalToUnit: false,
				Expr:        c.dibuilder.CreateExpression(nil),
				AlignInBits: uint32(alignment) * 8,
			})
			llvmGlobal.AddMetadata(0, diglobal)
		}
	}
	return llvmGlobal
}

// getGlobalInfo returns some information about a specific global.
func (c *context) getGlobalInfo(g *ssa.Global) globalInfo {
	if info, ok := c.globalInfos[g]; ok {
		return info
	}
	info := globalInfo{
		// Pick the default linkName.
		linkName: g.RelString(nil),
	}
	// Check for //go: pragmas, which may change the link name (among others).
	astInfo := c.astComments[info.linkName]
	if astInfo.doc != nil {
		info.parsePragmas(astInfo, c, g)
	}
	c.globalInfos[g] = info
	return info
}

type astGlobalInfo struct {
	doc            *ast.CommentGroup
	hasInitializer bool
}

// Parse //go: pragma comments from the source. In particular, it parses the
// //go:extern and //go:linkname pragmas on globals.
func (info *globalInfo) parsePragmas(astInfo astGlobalInfo, c *context, g *ssa.Global) {
	for _, comment := range astInfo.doc.List {
		if !strings.HasPrefix(comment.Text, "//go:") {
			continue
		}
		parts := strings.Fields(comment.Text)
		switch parts[0] {
		case "//go:extern":
			if len(parts) > 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected at most one parameter to //go:extern, not %d", len(parts)-1))
				continue
			}
			info.extern = true
			if len(parts) == 2 {
				info.linkName = parts[1]
			}
		case "//go:align":
			if len(parts) != 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected one parameter to //go:align, not %d", len(parts)-1))
				continue
			}
			align, err := strconv.Atoi(parts[1])
			if err != nil {
				c.addPragmaError(comment, "//go:align parameter must be an integer")
				continue
			}
			info.align = align
		case "//go:section":
			if len(parts) != 2 {
				c.addPragmaError(comment, fmt.Sprintf("expected one parameter to //go:section, not %d", len(parts)-1))
				continue
			}
			info.section = parts[1]
		case "//go:linkname":
			if len(parts) != 3 || parts[1] != g.Name() {
				continue
			}
			// Only enable go:linkname when the package imports "unsafe".
			// This is a slightly looser requirement than what gc uses: gc
			// requires the file to import "unsafe", not the package as a
			// whole.
			if slices.Contains(g.Pkg.Pkg.Imports(), types.Unsafe) {
				info.linkName = parts[2]
				if strings.Contains(parts[2], ".") && !astInfo.hasInitializer {
					info.extern = true
				}
			}
		}
	}
}
