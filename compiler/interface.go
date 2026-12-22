package compiler

// This file transforms interface-related instructions (*ssa.MakeInterface,
// *ssa.TypeAssert, calls on interface types) to an intermediate IR form, to be
// lowered to the final form by the interface lowering pass. See
// interface-lowering.go for more details.

import (
	"encoding/binary"
	"fmt"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// numMethodHasMethodSet is a flag in bit 15 of the numMethod field (uint16) in
// Named, Pointer, and Struct type descriptors. When set, an inline method set
// is present in the type descriptor. Must match the constant in
// src/internal/reflectlite/type.go.
const numMethodHasMethodSet = 0x8000

func reflectTypeName(typ *types.Named) string {
	name := typ.Obj().Name()
	if typ.TypeArgs().Len() == 0 {
		return name
	}
	args := make([]string, typ.TypeArgs().Len())
	for i := range args {
		args[i] = reflectTypeArgumentName(typ.TypeArgs().At(i))
	}
	return name + "[" + strings.Join(args, ",") + "]"
}

// Generic arguments use the Go compiler's LinkString format.
// https://github.com/golang/go/blob/master/src/cmd/compile/internal/types/fmt.go
func reflectTypeArgumentName(typ types.Type) string {
	switch typ := types.Unalias(typ).(type) {
	case *types.Basic:
		return basicTypeNames[typ.Kind()]
	case *types.Named:
		name := reflectTypeName(typ)
		if pkg := typ.Obj().Pkg(); pkg != nil {
			name = pkg.Path() + "." + name
		}
		return name
	case *types.Pointer:
		return "*" + reflectTypeArgumentName(typ.Elem())
	case *types.Slice:
		return "[]" + reflectTypeArgumentName(typ.Elem())
	case *types.Array:
		return "[" + strconv.FormatInt(typ.Len(), 10) + "]" + reflectTypeArgumentName(typ.Elem())
	case *types.Map:
		return "map[" + reflectTypeArgumentName(typ.Key()) + "]" + reflectTypeArgumentName(typ.Elem())
	case *types.Chan:
		elem := reflectTypeArgumentName(typ.Elem())
		switch typ.Dir() {
		case types.SendOnly:
			return "chan<- " + elem
		case types.RecvOnly:
			return "<-chan " + elem
		default:
			if ch, ok := types.Unalias(typ.Elem()).(*types.Chan); ok && ch.Dir() == types.RecvOnly {
				elem = "(" + elem + ")"
			}
			return "chan " + elem
		}
	case *types.Signature:
		params := make([]string, typ.Params().Len())
		for i := range params {
			param := typ.Params().At(i).Type()
			if typ.Variadic() && i == len(params)-1 {
				params[i] = "..." + reflectTypeArgumentName(param.(*types.Slice).Elem())
			} else {
				params[i] = reflectTypeArgumentName(param)
			}
		}
		name := "func(" + strings.Join(params, ", ") + ")"
		results := make([]string, typ.Results().Len())
		for i := range results {
			results[i] = reflectTypeArgumentName(typ.Results().At(i).Type())
		}
		switch len(results) {
		case 0:
			return name
		case 1:
			return name + " " + results[0]
		default:
			return name + " (" + strings.Join(results, ", ") + ")"
		}
	case *types.Struct:
		if typ.NumFields() == 0 {
			return "struct {}"
		}
		fields := make([]string, typ.NumFields())
		for i := range fields {
			field := typ.Field(i)
			name := field.Name()
			if !field.Exported() && field.Pkg() != nil {
				name = field.Pkg().Path() + "." + name
			}
			separator := " "
			if field.Embedded() {
				separator = " = "
				base := types.Unalias(field.Type())
				if ptr, ok := base.(*types.Pointer); ok {
					base = types.Unalias(ptr.Elem())
				}
				if named, ok := base.(*types.Named); ok && field.Name() == reflectTypeName(named) &&
					(field.Exported() || field.Pkg() == named.Obj().Pkg()) {
					name, separator = "", ""
				}
			}
			fields[i] = name + separator + reflectTypeArgumentName(field.Type())
			if tag := typ.Tag(i); tag != "" {
				fields[i] += " " + strconv.Quote(tag)
			}
		}
		return "struct { " + strings.Join(fields, "; ") + " }"
	case *types.Interface:
		methods := make([]*types.Func, typ.NumMethods())
		for i := range methods {
			methods[i] = typ.Method(i)
		}
		sort.Slice(methods, func(i, j int) bool {
			a, b := methods[i], methods[j]
			if a.Exported() != b.Exported() {
				return a.Exported()
			}
			if a.Name() != b.Name() {
				return a.Name() < b.Name()
			}
			return a.Pkg().Path() < b.Pkg().Path()
		})
		names := make([]string, len(methods))
		for i, method := range methods {
			name := method.Name()
			if !method.Exported() && method.Pkg() != nil {
				name = method.Pkg().Path() + "." + name
			}
			names[i] = name + strings.TrimPrefix(reflectTypeArgumentName(method.Type()), "func")
		}
		if len(names) == 0 {
			return "interface {}"
		}
		return "interface { " + strings.Join(names, "; ") + " }"
	default:
		panic("compiler: unsupported generic type argument " + typ.String())
	}
}

// Type kinds for basic types.
// They must match the constants for the Kind type in src/reflect/type.go.
var basicTypes = [...]uint8{
	types.Bool:          1,
	types.Int:           2,
	types.Int8:          3,
	types.Int16:         4,
	types.Int32:         5,
	types.Int64:         6,
	types.Uint:          7,
	types.Uint8:         8,
	types.Uint16:        9,
	types.Uint32:        10,
	types.Uint64:        11,
	types.Uintptr:       12,
	types.Float32:       13,
	types.Float64:       14,
	types.Complex64:     15,
	types.Complex128:    16,
	types.String:        17,
	types.UnsafePointer: 18,
}

// These must also match the constants for the Kind type in src/reflect/type.go.
const (
	typeKindChan      = 19
	typeKindInterface = 20
	typeKindPointer   = 21
	typeKindSlice     = 22
	typeKindArray     = 23
	typeKindSignature = 24
	typeKindMap       = 25
	typeKindStruct    = 26
)

// Flags stored in the first byte of the struct field byte array. Must be kept
// up to date with src/reflect/type.go.
const (
	structFieldFlagAnonymous = 1 << iota
	structFieldFlagHasTag
	structFieldFlagIsExported
	structFieldFlagIsEmbedded
)

type reflectChanDir int

const (
	refRecvDir reflectChanDir            = 1 << iota // <-chan
	refSendDir                                       // chan<-
	refBothDir = refRecvDir | refSendDir             // chan
)

// createMakeInterface emits the LLVM IR for the *ssa.MakeInterface instruction.
// It tries to put the type in the interface value, but if that's not possible,
// it will do an allocation of the right size and put that in the interface
// value field.
//
// An interface value is a {typecode, value} tuple named runtime._interface.
func (b *builder) createMakeInterface(val llvm.Value, typ types.Type, pos token.Pos) llvm.Value {
	itfValue := b.emitPointerPack([]llvm.Value{val}, pos)
	return b.createMakeInterfaceFromPointer(itfValue, typ)
}

func (b *builder) createMakeInterfaceFromPointer(itfValue llvm.Value, typ types.Type) llvm.Value {
	itfType := b.getTypeCode(typ)
	itf := llvm.Undef(b.getLLVMRuntimeType("_interface"))
	itf = b.CreateInsertValue(itf, itfType, 0, "")
	itf = b.CreateInsertValue(itf, itfValue, 1, "")
	return itf
}

// extractValueFromInterface extract the value from an interface value
// (runtime._interface) under the assumption that it is of the type given in
// llvmType. The behavior is undefined if the interface is nil or llvmType
// doesn't match the underlying type of the interface.
func (b *builder) extractValueFromInterface(itf llvm.Value, llvmType llvm.Type) llvm.Value {
	valuePtr := b.CreateExtractValue(itf, 1, "typeassert.value.ptr")
	if b.isIndirectAggregate(llvmType) {
		return valuePtr
	}
	return b.emitPointerUnpack(valuePtr, []llvm.Type{llvmType})[0]
}

func (b *builder) extractValuePointerFromInterface(itf llvm.Value) llvm.Value {
	return b.CreateExtractValue(itf, 1, "typeassert.value.ptr")
}

// createDecomposeInterface returns the type code and value words of the
// interface argument of runtime.decomposeInterface.
func (b *builder) createDecomposeInterface(instr *ssa.CallCommon) (llvm.Value, error) {
	results := instr.Signature().Results()
	if len(instr.Args) != 1 || results.Len() != 2 {
		return llvm.Value{}, b.makeError(instr.Pos(), "unsupported signature for runtime.decomposeInterface")
	}
	itf := b.getValue(instr.Args[0], getPos(instr))
	resultType := b.getLLVMType(results)
	words := resultType.StructElementTypes()
	if itf.Type() != b.getLLVMRuntimeType("_interface") || words[0] != b.dataPtrType || words[1] != b.dataPtrType {
		return llvm.Value{}, b.makeError(instr.Pos(), "unsupported signature for runtime.decomposeInterface")
	}
	result := llvm.Undef(resultType)
	result = b.CreateInsertValue(result, b.CreateExtractValue(itf, 0, "typecode"), 0, "")
	return b.CreateInsertValue(result, b.CreateExtractValue(itf, 1, "value"), 1, ""), nil
}

func (c *context) pkgPathPtr(pkgpath string) llvm.Value {
	pkgpathName := "reflect/types.type.pkgpath.empty"
	if pkgpath != "" {
		pkgpathName = "reflect/types.type.pkgpath:" + pkgpath
	}

	pkgpathGlobal := c.mod.NamedGlobal(pkgpathName)
	if pkgpathGlobal.IsNil() {
		pkgpathInitializer := c.ctx.ConstString(pkgpath+"\x00", false)
		pkgpathGlobal = llvm.AddGlobal(c.mod, pkgpathInitializer.Type(), pkgpathName)
		pkgpathGlobal.SetInitializer(pkgpathInitializer)
		pkgpathGlobal.SetAlignment(1)
		pkgpathGlobal.SetUnnamedAddr(true)
		pkgpathGlobal.SetLinkage(llvm.LinkOnceODRLinkage)
		pkgpathGlobal.SetGlobalConstant(true)
	}
	return pkgpathGlobal
}

// isGenericMethod returns true for a method that has its own type parameters
// (independent of any type parameters on its receiver), e.g. the N method in
// "func (r *Rand) N[Int intType](n Int) Int { ... }". Like the reflect
// package, such methods are excluded from runtime method sets: they aren't
// instantiated, so their signature can't be represented in a type code, and
// they can never satisfy an interface method anyway.
func isGenericMethod(fn *types.Func) bool {
	return fn.Signature().TypeParams().Len() > 0
}

// getTypeCode returns a reference to a type code.
// A type code is a pointer to a constant global that describes the type.
// This function returns a pointer to the 'kind' field (which might not be the
// first field in the struct).
func (c *context) getTypeCode(typ types.Type) llvm.Value {
	// Resolve alias types: alias types are resolved at compile time.
	typ = types.Unalias(typ)

	ms := c.program.MethodSets.MethodSet(typ)
	_, isInterface := typ.Underlying().(*types.Interface)
	_, isSignature := typ.(*types.Signature)

	// As defined in https://pkg.go.dev/reflect#Type:
	// NumMethod returns the number of methods accessible using Method.
	// For a non-interface type, it returns the number of exported methods.
	// For an interface type, it returns the number of exported and unexported methods.
	var numMethods int
	var hasMethodSet bool
	for method := range ms.Methods() {
		if isGenericMethod(method.Obj().(*types.Func)) {
			continue
		}
		hasMethodSet = true
		if isInterface || method.Obj().Exported() {
			numMethods++
		}
	}
	if isInterface {
		hasMethodSet = false
	}

	// Short-circuit all the global pointer logic here for pointers to pointers.
	if typ, ok := typ.(*types.Pointer); ok {
		if _, ok := types.Unalias(typ.Elem()).(*types.Pointer); ok {
			depth := 1
			for elem := typ.Elem(); ; depth++ {
				pointer, ok := types.Unalias(elem).(*types.Pointer)
				if !ok {
					break
				}
				elem = pointer.Elem()
			}
			if depth < compileopts.MaxTypePointerDepth {
				// For shallow pointers to pointers, increase the pointer by 1.
				ptr := c.getTypeCode(typ.Elem())
				return llvm.ConstGEP(c.i8, ptr, []llvm.Value{
					llvm.ConstInt(c.i32, 1, false),
				})
			}
		}
	}

	typeCodeName, isLocal := c.getTypeCodeName(typ)
	globalName := "reflect/types.type:" + typeCodeName
	var global llvm.Value
	if isLocal {
		// This type is a named type inside a function, like this:
		//
		//     func foo() any {
		//         type named int
		//         return named(0)
		//     }
		if obj := c.interfaceTypes.At(typ); obj != nil {
			global = obj.(llvm.Value)
		}
	} else {
		// Regular type (named or otherwise).
		global = c.mod.NamedGlobal(globalName)
	}
	if global.IsNil() {
		var typeFields []llvm.Value
		var callAdapter llvm.Value
		var makeFuncAdapter llvm.Value
		// Define the type fields. These must match the structs in
		// src/reflect/type.go (ptrType, arrayType, etc). See the comment at the
		// top of src/reflect/type.go for more information on the layout of these structs.
		typeFieldTypes := []*types.Var{
			types.NewVar(token.NoPos, nil, "kind", types.Typ[types.Int8]),
		}
		// Compute the method set value for types that support methods.
		var methods []*types.Func
		for method := range ms.Methods() {
			fn := method.Obj().(*types.Func)
			if isGenericMethod(fn) {
				continue
			}
			methods = append(methods, fn)
		}
		methodSetType := types.NewStruct([]*types.Var{
			types.NewVar(token.NoPos, nil, "length", types.Typ[types.Uintptr]),
			types.NewVar(token.NoPos, nil, "signatures", types.NewArray(types.Typ[types.UnsafePointer], int64(len(methods)))),
			types.NewVar(token.NoPos, nil, "names", types.NewArray(types.Typ[types.UnsafePointer], int64(len(methods)))),
			types.NewVar(token.NoPos, nil, "types", types.NewArray(types.Typ[types.UnsafePointer], int64(len(methods)))),
			types.NewVar(token.NoPos, nil, "functions", types.NewArray(types.Typ[types.Uintptr], int64(len(methods)))),
		}, nil)
		var methodSetValue llvm.Value
		switch typ := typ.(type) {
		case *types.Basic:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
			)
		case *types.Named:
			name := reflectTypeName(typ)
			var pkgname string
			if pkg := typ.Obj().Pkg(); pkg != nil {
				pkgname = pkg.Name()
			}
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "underlying", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "pkgpath", types.Typ[types.UnsafePointer]),
			)
			if len(methods) > 0 {
				typeFieldTypes = append(typeFieldTypes,
					types.NewVar(token.NoPos, nil, "methods", methodSetType),
				)
			}
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "name", types.NewArray(types.Typ[types.Int8], int64(len(pkgname)+1+len(name)+1))),
			)
		case *types.Chan:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]), // reuse for select chan direction
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "elementType", types.Typ[types.UnsafePointer]),
			)
		case *types.Slice:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "elementType", types.Typ[types.UnsafePointer]),
			)
		case *types.Pointer:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "elementType", types.Typ[types.UnsafePointer]),
			)
			if len(methods) > 0 {
				typeFieldTypes = append(typeFieldTypes,
					types.NewVar(token.NoPos, nil, "methods", methodSetType),
				)
			}
		case *types.Array:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "elementType", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "length", types.Typ[types.Uintptr]),
				types.NewVar(token.NoPos, nil, "sliceOf", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "layout", types.Typ[types.UnsafePointer]),
			)
		case *types.Map:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "elementType", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "keyType", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "hashmapTypeInfo", types.Typ[types.UnsafePointer]),
			)
		case *types.Struct:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numMethods", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "pkgpath", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "size", types.Typ[types.Uint32]),
				types.NewVar(token.NoPos, nil, "numFields", types.Typ[types.Uint16]),
				types.NewVar(token.NoPos, nil, "layout", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "fields", types.NewArray(c.getRuntimeType("structField"), int64(typ.NumFields()))),
			)
			if len(methods) > 0 {
				typeFieldTypes = append(typeFieldTypes,
					types.NewVar(token.NoPos, nil, "methods", methodSetType),
				)
			}
		case *types.Interface:
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "methods", methodSetType),
			)
		case *types.Signature:
			numIn := typ.Params().Len()
			numOut := typ.Results().Len()
			adapterType := typ
			if typ.Recv() != nil {
				adapterType = types.NewSignatureType(nil, nil, nil, typ.Params(), typ.Results(), typ.Variadic())
			}
			callAdapter = llvm.ConstPtrToInt(c.getReflectCallWrapper(adapterType), c.uintptrType)
			makeFuncAdapter = llvm.ConstPtrToInt(c.getReflectMakeFuncWrapper(adapterType), c.uintptrType)
			typeFieldTypes = append(typeFieldTypes,
				types.NewVar(token.NoPos, nil, "numIn", types.Typ[types.Uint8]),
				types.NewVar(token.NoPos, nil, "numOut", types.Typ[types.Uint16]), // high bit = variadic
				types.NewVar(token.NoPos, nil, "ptrTo", types.Typ[types.UnsafePointer]),
				types.NewVar(token.NoPos, nil, "inOut", types.NewArray(types.Typ[types.UnsafePointer], int64(numIn+numOut))),
			)
		}
		if c.hasTypeIDField(typ) {
			typeFieldTypes = append([]*types.Var{typeFieldTypes[0],
				types.NewVar(token.NoPos, nil, "typeID", types.Typ[types.Uint8]),
			}, typeFieldTypes[1:]...)
		}
		if hasMethodSet {
			// This method set is appended at the start of the struct. It is
			// removed in the interface lowering pass.
			// TODO: don't remove these and instead do what upstream Go is doing
			// instead. See: https://research.swtch.com/interfaces. This can
			// likely be optimized in LLVM using
			// https://llvm.org/docs/TypeMetadata.html.
			typeFieldTypes = append([]*types.Var{
				types.NewVar(token.NoPos, nil, "methodSet", types.Typ[types.UnsafePointer]),
			}, typeFieldTypes...)
		} else if isSignature {
			typeFieldTypes = append([]*types.Var{
				types.NewVar(token.NoPos, nil, "funcAdapters", types.NewArray(types.Typ[types.Uintptr], 2)),
			}, typeFieldTypes...)
		}
		globalType := types.NewStruct(typeFieldTypes, nil)
		global = llvm.AddGlobal(c.mod, c.getLLVMType(globalType), globalName)
		if isLocal {
			c.interfaceTypes.Set(typ, global)
		}
		methodSetValue = c.getMethodSetValue(typ, methods)
		metabyte := getTypeKind(typ)

		// Precompute these so we don't have to calculate them at runtime.
		if types.Comparable(typ) {
			metabyte |= 1 << 6
			if c.isByteComparable(typ) {
				metabyte |= 1 << 7
			}
		}

		switch typ := typ.(type) {
		case *types.Basic:
			typeFields = []llvm.Value{c.getTypeCode(types.NewPointer(typ))}
		case *types.Named:
			name := reflectTypeName(typ)
			var pkgpath string
			var pkgname string
			if pkg := typ.Obj().Pkg(); pkg != nil {
				pkgpath = pkg.Path()
				pkgname = pkg.Name()
			}
			pkgPathPtr := c.pkgPathPtr(pkgpath)
			namedNumMethods := uint64(numMethods)
			if namedNumMethods&numMethodHasMethodSet != 0 {
				panic("numMethods overflow: too many exported methods on named type " + name)
			}
			if len(methods) > 0 {
				namedNumMethods |= numMethodHasMethodSet
			}
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, namedNumMethods, false), // numMethods
				c.getTypeCode(types.NewPointer(typ)),         // ptrTo
				c.getTypeCode(typ.Underlying()),              // underlying
				pkgPathPtr,                                   // pkgpath pointer
			}
			if len(methods) > 0 {
				typeFields = append(typeFields, methodSetValue) // methods
			}
			typeFields = append(typeFields, c.ctx.ConstString(pkgname+"."+name+"\x00", false)) // name
			metabyte |= 1 << 5                                                                 // "named" flag
		case *types.Chan:
			var dir reflectChanDir
			switch typ.Dir() {
			case types.SendRecv:
				dir = refBothDir
			case types.RecvOnly:
				dir = refRecvDir
			case types.SendOnly:
				dir = refSendDir
			}

			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, uint64(dir), false), // actually channel direction
				c.getTypeCode(types.NewPointer(typ)),     // ptrTo
				c.getTypeCode(typ.Elem()),                // elementType
			}
		case *types.Slice:
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, 0, false),       // numMethods
				c.getTypeCode(types.NewPointer(typ)), // ptrTo
				c.getTypeCode(typ.Elem()),            // elementType
			}
		case *types.Pointer:
			ptrNumMethods := uint64(numMethods)
			if ptrNumMethods&numMethodHasMethodSet != 0 {
				panic("numMethods overflow: too many exported methods on pointer type")
			}
			if len(methods) > 0 {
				ptrNumMethods |= numMethodHasMethodSet
			}
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, ptrNumMethods, false), // numMethods
				c.getTypeCode(typ.Elem()),
			}
			if len(methods) > 0 {
				typeFields = append(typeFields, methodSetValue)
			}
		case *types.Array:
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, 0, false),                         // numMethods
				c.getTypeCode(types.NewPointer(typ)),                   // ptrTo
				c.getTypeCode(typ.Elem()),                              // elementType
				llvm.ConstInt(c.uintptrType, uint64(typ.Len()), false), // length
				c.getTypeCode(types.NewSlice(typ.Elem())),              // slicePtr
				c.createObjectLayout(c.getLLVMType(typ), token.NoPos),  // layout
			}
		case *types.Map:
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, 0, false),         // numMethods
				c.getTypeCode(types.NewPointer(typ)),   // ptrTo
				c.getTypeCode(typ.Elem()),              // elem
				c.getTypeCode(typ.Key()),               // key
				c.getHashmapTypeInfo(typ, token.NoPos), // hashmapTypeInfo
			}
		case *types.Struct:
			var pkgpath string
			if typ.NumFields() > 0 {
				if pkg := typ.Field(0).Pkg(); pkg != nil {
					pkgpath = pkg.Path()
				}
			}
			pkgPathPtr := c.pkgPathPtr(pkgpath)

			llvmStructType := c.getLLVMType(typ)
			size := c.targetData.TypeStoreSize(llvmStructType)
			structNumMethods := uint64(numMethods)
			if structNumMethods&numMethodHasMethodSet != 0 {
				panic("numMethods overflow: too many exported methods on struct type")
			}
			if len(methods) > 0 {
				structNumMethods |= numMethodHasMethodSet
			}
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i16, structNumMethods, false), // numMethods
				c.getTypeCode(types.NewPointer(typ)),          // ptrTo
				pkgPathPtr,
				llvm.ConstInt(c.i32, size, false),                    // size
				llvm.ConstInt(c.i16, uint64(typ.NumFields()), false), // numFields
				c.createObjectLayout(llvmStructType, token.NoPos),    // layout
			}
			structFieldType := c.getLLVMRuntimeType("structField")

			var fields []llvm.Value
			for i := 0; i < typ.NumFields(); i++ {
				field := typ.Field(i)
				offset := c.targetData.ElementOffset(llvmStructType, i)
				var flags uint8
				if field.Anonymous() {
					flags |= structFieldFlagAnonymous
				}
				if typ.Tag(i) != "" {
					flags |= structFieldFlagHasTag
				}
				if token.IsExported(field.Name()) {
					flags |= structFieldFlagIsExported
				}
				if field.Embedded() {
					flags |= structFieldFlagIsEmbedded
				}

				var offsBytes [binary.MaxVarintLen32]byte
				offLen := binary.PutUvarint(offsBytes[:], offset)

				data := string(flags) + string(offsBytes[:offLen]) + field.Name() + "\x00"
				if typ.Tag(i) != "" {
					var tagBytes [binary.MaxVarintLen64]byte
					tagLen := binary.PutUvarint(tagBytes[:], uint64(len(typ.Tag(i))))
					data += string(tagBytes[:tagLen]) + typ.Tag(i)
				}
				dataInitializer := c.ctx.ConstString(data, false)
				dataGlobal := llvm.AddGlobal(c.mod, dataInitializer.Type(), globalName+"."+field.Name())
				dataGlobal.SetInitializer(dataInitializer)
				dataGlobal.SetAlignment(1)
				dataGlobal.SetUnnamedAddr(true)
				dataGlobal.SetLinkage(llvm.InternalLinkage)
				dataGlobal.SetGlobalConstant(true)
				fieldType := c.getTypeCode(field.Type())
				fields = append(fields, llvm.ConstNamedStruct(structFieldType, []llvm.Value{
					fieldType,
					dataGlobal,
				}))
			}
			typeFields = append(typeFields, llvm.ConstArray(structFieldType, fields))
			if len(methods) > 0 {
				typeFields = append(typeFields, methodSetValue)
			}
		case *types.Interface:
			typeFields = []llvm.Value{
				c.getTypeCode(types.NewPointer(typ)),
				methodSetValue,
			}
		case *types.Signature:
			params := typ.Params()
			results := typ.Results()
			if params.Len() >= 0x100 {
				c.addError(token.NoPos, fmt.Sprintf("too many function parameters for typecode (%d): %s", params.Len(), typ.String()))
			}
			if results.Len() >= 0x8000 {
				c.addError(token.NoPos, fmt.Sprintf("too many function results for typecode (%d): %s", results.Len(), typ.String()))
			}
			numOut := uint64(results.Len())
			if typ.Variadic() {
				numOut |= 0x8000
			}
			inOut := make([]llvm.Value, 0, params.Len()+results.Len())
			for v := range params.Variables() {
				inOut = append(inOut, c.getTypeCode(v.Type()))
			}
			for v := range results.Variables() {
				inOut = append(inOut, c.getTypeCode(v.Type()))
			}
			typeFields = []llvm.Value{
				llvm.ConstInt(c.i8, uint64(params.Len()), false),
				llvm.ConstInt(c.i16, numOut, false),
				c.getTypeCode(types.NewPointer(typ)),
				llvm.ConstArray(c.dataPtrType, inOut),
			}
		}
		// Prepend the common RawType field.
		if c.hasTypeIDField(typ) {
			typeFields = append([]llvm.Value{llvm.ConstInt(c.i8, 0, false)}, typeFields...)
		}
		typeFields = append([]llvm.Value{
			llvm.ConstInt(c.i8, uint64(metabyte), false),
		}, typeFields...)
		if hasMethodSet {
			typeFields = append([]llvm.Value{
				c.getTypeMethodSet(typ),
			}, typeFields...)
		} else if isSignature {
			adapters := llvm.ConstArray(c.uintptrType, []llvm.Value{callAdapter, makeFuncAdapter})
			typeFields = append([]llvm.Value{adapters}, typeFields...)
		}
		alignment := max(c.ptrBits/8, 4)
		globalValue := c.ctx.ConstStruct(typeFields, false)
		global.SetInitializer(globalValue)
		if isLocal {
			global.SetLinkage(llvm.InternalLinkage)
		} else {
			global.SetLinkage(llvm.LinkOnceODRLinkage)
		}
		global.SetGlobalConstant(true)
		global.SetAlignment(alignment)
		if c.Debug {
			file := c.getDIFile("<Go type>")
			diglobal := c.dibuilder.CreateGlobalVariableExpression(file, llvm.DIGlobalVariableExpression{
				Name:        "type " + typ.String(),
				File:        file,
				Line:        1,
				Type:        c.getDIType(globalType),
				LocalToUnit: false,
				Expr:        c.dibuilder.CreateExpression(nil),
				AlignInBits: uint32(alignment * 8),
			})
			global.AddMetadata(0, diglobal)
		}
	}
	offset := uint64(0)
	if hasMethodSet || isSignature {
		// Temporary metadata precedes the kind field until interface lowering.
		offset = 1
	}
	return llvm.ConstGEP(global.GlobalValueType(), global, []llvm.Value{
		llvm.ConstInt(c.i32, 0, false),
		llvm.ConstInt(c.i32, offset, false),
	})
}

// hasTypeIDField reports whether the descriptor of typ has a type ID byte after
// the kind byte. It must match typeIDField in src/internal/reflectlite.
func (c *context) hasTypeIDField(typ types.Type) bool {
	if c.targetData.ABITypeAlignment(c.i16) < 2 {
		// AVR, where numMethod directly follows the kind byte.
		return false
	}
	switch typ.(type) {
	case *types.Named, *types.Chan, *types.Slice, *types.Pointer, *types.Array, *types.Map, *types.Struct:
		return true
	}
	return false
}

func (c *context) getReflectCallWrapper(sig *types.Signature) llvm.Value {
	typeName, _ := c.getTypeCodeName(sig)
	name := "reflect/call:" + typeName
	if wrapper := c.mod.NamedFunction(name); !wrapper.IsNil() {
		return wrapper
	}

	wrapperType := llvm.FunctionType(c.ctx.VoidType(), []llvm.Type{
		c.uintptrType,
		c.dataPtrType,
		c.dataPtrType,
		c.dataPtrType,
		c.dataPtrType,
	}, false)
	wrapper := llvm.AddFunction(c.mod, name, wrapperType)
	wrapper.SetLinkage(llvm.WeakODRLinkage)
	c.addStandardAttributes(wrapper)

	irbuilder := c.mod.NewBuilder()
	defer irbuilder.Dispose()
	b := &builder{context: c, Builder: irbuilder}
	entry := c.ctx.AddBasicBlock(wrapper, "entry")
	b.SetInsertPointAtEnd(entry)

	fn := b.CreateIntToPtr(wrapper.Param(0), c.funcPtrType, "")
	context := wrapper.Param(1)
	args := wrapper.Param(2)
	results := wrapper.Param(3)
	abi := c.getFunctionABI(sig, false)

	var callArgs []llvm.Value
	var indirectResult llvm.Value
	if abi.indirectResult {
		indirectResult = b.CreateAlloca(abi.resultType, "result")
		callArgs = append(callArgs, indirectResult)
	}
	for i, param := range abi.params {
		slot := b.CreateInBoundsGEP(c.dataPtrType, args, []llvm.Value{
			llvm.ConstInt(c.ctx.Int32Type(), uint64(i), false),
		}, "")
		valuePtr := b.CreateLoad(c.dataPtrType, slot, "")
		if param.indirect {
			callArgs = append(callArgs, valuePtr)
			continue
		}
		var value llvm.Value
		if c.targetData.TypeAllocSize(param.llvmType) == 0 {
			value = llvm.ConstNull(param.llvmType)
		} else {
			value = b.CreateLoad(param.llvmType, valuePtr, "")
		}
		callArgs = append(callArgs, b.expandFormalParam(value)...)
	}
	callArgs = append(callArgs, context)

	call := b.CreateCall(c.getLLVMFunctionType(sig), fn, callArgs, "")
	var result llvm.Value
	if abi.indirectResult {
		result = b.CreateLoad(abi.resultType, indirectResult, "")
	} else {
		result = call
	}

	for i := 0; i < sig.Results().Len(); i++ {
		resultType := c.getLLVMType(sig.Results().At(i).Type())
		if c.targetData.TypeAllocSize(resultType) == 0 {
			continue
		}
		slot := b.CreateInBoundsGEP(c.dataPtrType, results, []llvm.Value{
			llvm.ConstInt(c.ctx.Int32Type(), uint64(i), false),
		}, "")
		resultPtr := b.CreateLoad(c.dataPtrType, slot, "")
		value := result
		if sig.Results().Len() != 1 {
			value = b.CreateExtractValue(result, i, "")
		}
		b.CreateStore(value, resultPtr)
	}
	b.CreateRetVoid()

	return wrapper
}

func (c *context) getReflectMakeFuncWrapper(sig *types.Signature) llvm.Value {
	typeName, _ := c.getTypeCodeName(sig)
	return c.getReflectMakeFuncWrapperForABI(sig, "reflect/makefunc:"+typeName, c.getFunctionABI(sig, false))
}

func (c *context) getReflectDynamicMethodWrapper(method *types.Signature) {
	sig := types.NewSignatureType(nil, nil, nil, method.Params(), method.Results(), method.Variadic())
	c.getReflectMakeFuncWrapper(sig)
	ordinary := c.getFunctionABI(sig, false)
	// The invoke ABI budgets the receiver and typecode before lowering arguments.
	invoke := c.getInterfaceFunctionABI(method)
	invoke.params = invoke.params[1:]
	for i, param := range invoke.params {
		if param.indirect != ordinary.params[i].indirect {
			typeName, _ := c.getTypeCodeName(sig)
			c.getReflectMakeFuncWrapperForABI(sig, "reflect/makefunc:interface:"+typeName, invoke)
			return
		}
	}
}

func (c *context) getReflectMakeFuncWrapperForABI(sig *types.Signature, name string, abi functionABI) llvm.Value {
	if wrapper := c.mod.NamedFunction(name); !wrapper.IsNil() {
		return wrapper
	}

	wrapper := llvm.AddFunction(c.mod, name, c.getLLVMFunctionTypeForABI(abi))
	wrapper.SetLinkage(llvm.WeakODRLinkage)
	c.addStandardAttributes(wrapper)

	irbuilder := c.mod.NewBuilder()
	defer irbuilder.Dispose()
	b := &builder{context: c, Builder: irbuilder}
	entry := c.ctx.AddBasicBlock(wrapper, "entry")
	b.SetInsertPointAtEnd(entry)

	params := wrapper.Params()
	paramIndex := 0
	var indirectResult llvm.Value
	if abi.indirectResult {
		indirectResult = params[paramIndex]
		paramIndex++
	}

	argPointers := make([]llvm.Value, len(abi.params))
	for i, param := range abi.params {
		if param.indirect {
			argPointers[i] = params[paramIndex]
			paramIndex++
			continue
		}

		fields := b.expandDirectFormalParamType(param.llvmType, "", nil)
		value := b.collapseFormalParam(param.llvmType, params[paramIndex:paramIndex+len(fields)])
		paramIndex += len(fields)
		storage := b.CreateAlloca(param.llvmType, "arg")
		if c.targetData.TypeAllocSize(param.llvmType) != 0 {
			b.CreateStore(value, storage)
		}
		argPointers[i] = storage
	}
	context := params[paramIndex]

	resultPointers := make([]llvm.Value, sig.Results().Len())
	for i := range resultPointers {
		resultType := c.getLLVMType(sig.Results().At(i).Type())
		resultPointers[i] = b.CreateAlloca(resultType, "result")
	}

	makePointerArray := func(values []llvm.Value, name string) llvm.Value {
		if len(values) == 0 {
			return llvm.ConstPointerNull(c.dataPtrType)
		}
		arrayType := llvm.ArrayType(c.dataPtrType, len(values))
		array := b.CreateAlloca(arrayType, name)
		for i, value := range values {
			slot := b.CreateInBoundsGEP(arrayType, array, []llvm.Value{
				llvm.ConstInt(c.ctx.Int32Type(), 0, false),
				llvm.ConstInt(c.ctx.Int32Type(), uint64(i), false),
			}, "")
			b.CreateStore(value, slot)
		}
		return b.CreateInBoundsGEP(arrayType, array, []llvm.Value{
			llvm.ConstInt(c.ctx.Int32Type(), 0, false),
			llvm.ConstInt(c.ctx.Int32Type(), 0, false),
		}, "")
	}

	helperType := llvm.FunctionType(c.ctx.VoidType(), []llvm.Type{
		c.dataPtrType,
		c.dataPtrType,
		c.dataPtrType,
		c.dataPtrType,
	}, false)
	helper := c.mod.NamedFunction("internal/reflectlite.makeFuncCall")
	if helper.IsNil() {
		helper = llvm.AddFunction(c.mod, "internal/reflectlite.makeFuncCall", helperType)
		c.addStandardDeclaredAttributes(helper)
	}
	b.CreateCall(helperType, helper, []llvm.Value{
		context,
		makePointerArray(argPointers, "args"),
		makePointerArray(resultPointers, "results"),
		llvm.Undef(c.dataPtrType),
	}, "")

	var result llvm.Value
	switch sig.Results().Len() {
	case 0:
	case 1:
		resultType := c.getLLVMType(sig.Results().At(0).Type())
		if c.targetData.TypeAllocSize(resultType) == 0 {
			result = llvm.ConstNull(resultType)
		} else {
			result = b.CreateLoad(resultType, resultPointers[0], "")
		}
	default:
		result = llvm.ConstNull(abi.resultType)
		for i, resultPtr := range resultPointers {
			resultType := c.getLLVMType(sig.Results().At(i).Type())
			if c.targetData.TypeAllocSize(resultType) == 0 {
				continue
			}
			value := b.CreateLoad(resultType, resultPtr, "")
			result = b.CreateInsertValue(result, value, i, "")
		}
	}

	if abi.indirectResult {
		b.CreateStore(result, indirectResult)
		b.CreateRetVoid()
	} else if sig.Results().Len() == 0 {
		b.CreateRetVoid()
	} else {
		b.CreateRet(result)
	}

	c.requireReflectDynamicMethodHelpers()
	return wrapper
}

func (c *context) requireReflectDynamicMethodHelpers() {
	helpers := []struct {
		name       string
		resultType llvm.Type
		paramTypes []llvm.Type
	}{
		{
			name:       "internal/reflectlite.dynamicMethodContext",
			resultType: c.dataPtrType,
			paramTypes: []llvm.Type{c.dataPtrType, c.dataPtrType, c.dataPtrType, c.dataPtrType},
		},
		{
			name:       "internal/reflectlite.dynamicTypeHasMethod",
			resultType: c.ctx.Int1Type(),
			paramTypes: []llvm.Type{c.dataPtrType, c.dataPtrType, c.dataPtrType},
		},
	}
	for _, helper := range helpers {
		fn := c.mod.NamedFunction(helper.name)
		if fn.IsNil() {
			fn = llvm.AddFunction(c.mod, helper.name, llvm.FunctionType(helper.resultType, helper.paramTypes, false))
			c.addStandardDeclaredAttributes(fn)
		}
		linkName := "reflect/dynamicmethod.link:" + helper.name
		if c.mod.NamedGlobal(linkName).IsNil() {
			link := llvm.AddGlobal(c.mod, c.dataPtrType, linkName)
			link.SetInitializer(llvm.ConstPointerCast(fn, c.dataPtrType))
			link.SetLinkage(llvm.WeakODRLinkage)
			link.SetGlobalConstant(true)
		}
	}
}

// getTypeKind returns the type kind for the given type, as defined by
// reflect.Kind.
func getTypeKind(t types.Type) uint8 {
	switch t := t.Underlying().(type) {
	case *types.Basic:
		return basicTypes[t.Kind()]
	case *types.Chan:
		return typeKindChan
	case *types.Interface:
		return typeKindInterface
	case *types.Pointer:
		return typeKindPointer
	case *types.Slice:
		return typeKindSlice
	case *types.Array:
		return typeKindArray
	case *types.Signature:
		return typeKindSignature
	case *types.Map:
		return typeKindMap
	case *types.Struct:
		return typeKindStruct
	default:
		panic("unknown type")
	}
}

var basicTypeNames = [...]string{
	types.Bool:          "bool",
	types.Int:           "int",
	types.Int8:          "int8",
	types.Int16:         "int16",
	types.Int32:         "int32",
	types.Int64:         "int64",
	types.Uint:          "uint",
	types.Uint8:         "uint8",
	types.Uint16:        "uint16",
	types.Uint32:        "uint32",
	types.Uint64:        "uint64",
	types.Uintptr:       "uintptr",
	types.Float32:       "float32",
	types.Float64:       "float64",
	types.Complex64:     "complex64",
	types.Complex128:    "complex128",
	types.String:        "string",
	types.UnsafePointer: "unsafe.Pointer",
}

// getTypeCodeName returns a name for this type that can be used in the
// interface lowering pass to assign type codes as expected by the reflect
// package. See getTypeCodeNum.
//
// isLocal is true when the type is declared inside a function body.
// Such types need a per-declaration (or per instantiation) suffix
// because their printed names are not unique.
//
// Ordinary function-local types (TypeName.Parent() != nil) are
// disambiguated lazily from their declaration position: every
// declaration in the package has a distinct (file, line, column)
// triple, and the position is taken un-//line-adjusted so it is
// stable across builds. Such types are only nameable inside their
// declaring package, so the name does not need to agree with anything
// computed in another package.
//
// Synthetic locals (TypeName.Parent() == nil), produced by generic
// instantiation, are pre-registered by scanLocalTypes because their
// names must agree across packages that materialize the same instance.
func (c *context) getTypeCodeName(t types.Type) (name string, isLocal bool) {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		tn := t.Obj()
		if tn.Pkg() == nil || tn.Parent() == tn.Pkg().Scope() {
			name := tn.Name()
			if tn.Pkg() != nil {
				name = tn.Pkg().Path() + "." + name
			}
			isLocal := false
			if targs := t.TypeArgs(); targs.Len() != 0 {
				parts := make([]string, targs.Len())
				for i := range parts {
					var local bool
					parts[i], local = c.getTypeCodeName(targs.At(i))
					isLocal = isLocal || local
				}
				name += "[" + strings.Join(parts, ",") + "]"
			}
			return "named:" + name, isLocal
		}
		if tn.Parent() != nil {
			// Ordinary function-local type. Use the un-//line-adjusted
			// declaration position as the disambiguator.
			pos := c.program.Fset.PositionFor(tn.Pos(), false)
			return fmt.Sprintf("named:%s$%s:%d:%d", t.String(), filepath.Base(pos.Filename), pos.Line, pos.Column), true
		}
		// Synthetic local from generic instantiation: must have been
		// pre-registered by scanLocalTypes.
		v := c.localTypeNames.At(t)
		if v == nil {
			panic("compiler: synthetic local type " + tn.Name() + " was not registered by scanLocalTypes")
		}
		return "named:" + v.(string), true
	case *types.Array:
		s, isLocal := c.getTypeCodeName(t.Elem())
		return "array:" + strconv.FormatInt(t.Len(), 10) + ":" + s, isLocal
	case *types.Basic:
		return "basic:" + basicTypeNames[t.Kind()], false
	case *types.Chan:
		s, isLocal := c.getTypeCodeName(t.Elem())
		var dir string
		switch t.Dir() {
		case types.SendOnly:
			dir = "s:"
		case types.RecvOnly:
			dir = "r:"
		case types.SendRecv:
			dir = "sr:"
		}

		return "chan:" + dir + s, isLocal
	case *types.Interface:
		isLocal := false
		methods := make([]string, t.NumMethods())
		for i := 0; i < t.NumMethods(); i++ {
			name := t.Method(i).Name()
			if !token.IsExported(name) {
				name = t.Method(i).Pkg().Path() + "." + name
			}
			s, local := c.getTypeCodeName(t.Method(i).Type())
			if local {
				isLocal = true
			}
			methods[i] = name + ":" + s
		}
		return "interface:" + "{" + strings.Join(methods, ",") + "}", isLocal
	case *types.Map:
		keyType, keyLocal := c.getTypeCodeName(t.Key())
		elemType, elemLocal := c.getTypeCodeName(t.Elem())
		return "map:" + "{" + keyType + "," + elemType + "}", keyLocal || elemLocal
	case *types.Pointer:
		s, isLocal := c.getTypeCodeName(t.Elem())
		return "pointer:" + s, isLocal
	case *types.Signature:
		isLocal := false
		params := make([]string, t.Params().Len())
		for i := 0; i < t.Params().Len(); i++ {
			s, local := c.getTypeCodeName(t.Params().At(i).Type())
			if local {
				isLocal = true
			}
			if t.Variadic() && i == len(params)-1 {
				s = "..." + s
			}
			params[i] = s
		}
		results := make([]string, t.Results().Len())
		for i := 0; i < t.Results().Len(); i++ {
			s, local := c.getTypeCodeName(t.Results().At(i).Type())
			if local {
				isLocal = true
			}
			results[i] = s
		}
		prefix := "func:"
		if t.Variadic() {
			prefix = "func:variadic:"
		}
		return prefix + "{" + strings.Join(params, ",") + "}{" + strings.Join(results, ",") + "}", isLocal
	case *types.Slice:
		s, isLocal := c.getTypeCodeName(t.Elem())
		return "slice:" + s, isLocal
	case *types.Struct:
		elems := make([]string, t.NumFields())
		isLocal := false
		for i := 0; i < t.NumFields(); i++ {
			field := t.Field(i)
			embedded := ""
			if field.Embedded() {
				embedded = "#"
			}
			s, local := c.getTypeCodeName(field.Type())
			if local {
				isLocal = true
			}
			name := field.Name()
			if !field.Exported() && field.Pkg() != nil {
				name = field.Pkg().Path() + "." + name
			}
			elems[i] = embedded + name + ":" + s
			if t.Tag(i) != "" {
				elems[i] += "`" + t.Tag(i) + "`"
			}
		}
		return "struct:" + "{" + strings.Join(elems, ",") + "}", isLocal
	default:
		panic("unknown type: " + t.String())
	}
}

// scanLocalTypes assigns names to every synthetic *types.TypeName
// (TypeName.Parent() == nil) reachable from this package and stores
// them in c.localTypeNames.
//
// Synthetic TypeNames are produced by generic instantiation: two
// instantiations of the same generic function (e.g. F[int] and
// F[string]) produce TypeNames with the same printed name and the
// same source position, so each is named with the enclosing instance's
// canonical function name as prefix. The function name encodes the type
// arguments, matching Go's runtime behavior, where F[int].Inner and
// F[string].Inner are distinct types even when Inner does not mention
// the type parameter.
//
// A given instance may be materialized by several packages (the body
// of F[int] is compiled in every package that calls F[int]); its
// reflect/types.type:* global has LinkOnceODRLinkage and is merged by
// name at link time. The chosen name therefore depends only on
// intrinsic SSA properties (the canonical function name and raw token.Pos),
// so any package compiling the same instance produces the same
// identifier.
//
// Ordinary function-local TypeNames (TypeName.Parent() != nil) are
// not handled here: they are nameable only inside their declaring
// package, and getTypeCodeName derives a stable per-declaration name
// for them directly from their source position.
func (c *context) scanLocalTypes(ssaPkg *ssa.Package) {
	// Locate every generic instance reachable from this package
	// (including instances declared in imported packages and any
	// function reached through an instance subtree).
	var instances []*ssa.Function
	seen := map[*ssa.Function]struct{}{}
	var walk func(fn *ssa.Function, inInstance bool)
	walk = func(fn *ssa.Function, inInstance bool) {
		if fn == nil {
			return
		}
		if _, ok := seen[fn]; ok {
			return
		}
		// fn belongs to an instance subtree if it is itself an
		// instantiation or if we reached it from one.
		//
		// len(TypeArgs()) is used instead of fn.Origin() because
		// Origin() may call Build() on fn's declaring package, which
		// would defeat per-package compilation.
		isInstanceRoot := len(fn.TypeArgs()) > 0
		if !isInstanceRoot && !inInstance && fn.Pkg != ssaPkg {
			return
		}
		if fn.Blocks == nil && fn.AnonFuncs == nil {
			return
		}
		seen[fn] = struct{}{}
		isInInstance := inInstance || isInstanceRoot
		if isInInstance {
			instances = append(instances, fn)
		}
		for _, anon := range fn.AnonFuncs {
			walk(anon, isInInstance)
		}
		var ops [10]*ssa.Value
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				for _, op := range instr.Operands(ops[:0]) {
					if op == nil || *op == nil {
						continue
					}
					if callee, ok := (*op).(*ssa.Function); ok {
						walk(callee, isInInstance)
					}
				}
			}
		}
	}
	for _, member := range ssaPkg.Members {
		switch m := member.(type) {
		case *ssa.Function:
			walk(m, false)
		case *ssa.Type:
			mset := c.program.MethodSets.MethodSet(m.Type())
			for method := range mset.Methods() {
				walk(c.program.MethodValue(method), false)
			}
			pmset := c.program.MethodSets.MethodSet(types.NewPointer(m.Type()))
			for method := range pmset.Methods() {
				walk(c.program.MethodValue(method), false)
			}
		}
	}

	// Registration is first-writer-wins (a synthetic TypeName may be
	// reachable from several instances), so visit instances in a
	// deterministic order. Pos() is a defensive tiebreaker.
	sort.Slice(instances, func(i, j int) bool {
		ri, rj := instances[i].RelString(nil), instances[j].RelString(nil)
		if ri != rj {
			return ri < rj
		}
		return instances[i].Pos() < instances[j].Pos()
	})
	for _, fn := range instances {
		c.registerSyntheticLocalTypes(fn)
	}
}

// registerSyntheticLocalTypes walks every type reachable from fn's
// body and records each synthetic *types.Named (TypeName.Parent() ==
// nil) in c.localTypeNames. Each is named with the canonical function
// name plus a per-function counter assigned in source order.
//
// First-writer-wins: a *types.Named already present in
// c.localTypeNames is left alone, so a synthetic type reachable from
// several instances keeps the name assigned by the first (in
// scanLocalTypes' deterministic order).
func (c *context) registerSyntheticLocalTypes(fn *ssa.Function) {
	var found []*types.Named
	seen := map[types.Type]struct{}{}
	var visit func(t types.Type)
	visit = func(t types.Type) {
		if t == nil {
			return
		}
		if _, ok := seen[t]; ok {
			return
		}
		seen[t] = struct{}{}
		switch t := t.(type) {
		case *types.Alias:
			visit(types.Unalias(t))
		case *types.Named:
			tn := t.Obj()
			if tn.Pkg() != nil && tn.Parent() == nil {
				if c.localTypeNames.At(t) == nil {
					// Reserve the slot so later calls within this
					// scanLocalTypes invocation skip it; the final
					// name is filled in after sorting, before any
					// getTypeCodeName lookups happen.
					c.localTypeNames.Set(t, "")
					found = append(found, t)
				}
			}
			targs := t.TypeArgs()
			for t := range targs.Types() {
				visit(t)
			}
			visit(t.Underlying())
		case *types.Pointer:
			visit(t.Elem())
		case *types.Slice:
			visit(t.Elem())
		case *types.Array:
			visit(t.Elem())
		case *types.Chan:
			visit(t.Elem())
		case *types.Map:
			visit(t.Key())
			visit(t.Elem())
		case *types.Struct:
			for field := range t.Fields() {
				visit(field.Type())
			}
		case *types.Signature:
			if p := t.Params(); p != nil {
				for v := range p.Variables() {
					visit(v.Type())
				}
			}
			if r := t.Results(); r != nil {
				for v := range r.Variables() {
					visit(v.Type())
				}
			}
		case *types.Tuple:
			for v := range t.Variables() {
				visit(v.Type())
			}
		case *types.Interface:
			// A synthetic local type can be reachable only through a
			// local interface's method signature, so descend into
			// them. getTypeCodeName encodes those signatures into
			// the interface's identifier, and the seen map breaks
			// cycles formed by methods that mention the interface
			// itself.
			for method := range t.Methods() {
				visit(method.Type())
			}
		}
	}
	for _, p := range fn.Params {
		visit(p.Type())
	}
	for _, fv := range fn.FreeVars {
		visit(fv.Type())
	}
	for _, l := range fn.Locals {
		visit(l.Type())
	}
	var ops [10]*ssa.Value
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if v, ok := instr.(ssa.Value); ok {
				visit(v.Type())
			}
			for _, op := range instr.Operands(ops[:0]) {
				if op != nil && *op != nil {
					visit((*op).Type())
				}
			}
		}
	}
	if len(found) == 0 {
		return
	}
	// Sort by raw token.Pos: this gives a total order on declarations
	// that is stable across builds and unaffected by //line directives
	// (which only adjust the human-facing position from Fset.Position).
	sort.Slice(found, func(i, j int) bool {
		return found[i].Obj().Pos() < found[j].Obj().Pos()
	})
	enclosing := c.canonicalFunctionName(fn)
	for i, named := range found {
		c.localTypeNames.Set(named, fmt.Sprintf("%s.%s$%d", enclosing, named.Obj().Name(), i))
	}
}

// getTypeMethodSet returns a reference (GEP) to a global method set. This
// method set should be unreferenced after the interface lowering pass.
func (c *context) getTypeMethodSet(typ types.Type) llvm.Value {
	typeName, _ := c.getTypeCodeName(typ)
	globalName := typeName + "$methodset"
	global := c.mod.NamedGlobal(globalName)
	if global.IsNil() {
		ms := c.program.MethodSets.MethodSet(typ)

		// Create method set.
		var signatures, wrappers []llvm.Value
		for method := range ms.Methods() {
			if isGenericMethod(method.Obj().(*types.Func)) {
				continue
			}
			signatureGlobal := c.getMethodSignature(method.Obj().(*types.Func))
			signatures = append(signatures, signatureGlobal)
			fn := c.program.MethodValue(method)
			llvmFnType, llvmFn := c.getFunction(fn)
			if llvmFn.IsNil() {
				// compiler error, so panic
				panic("cannot find function: " + c.getFunctionInfo(fn).linkName)
			}
			wrapper := c.getInterfaceInvokeWrapper(fn, llvmFnType, llvmFn)
			wrappers = append(wrappers, wrapper)
		}

		// Construct global value.
		globalValue := c.ctx.ConstStruct([]llvm.Value{
			llvm.ConstInt(c.uintptrType, uint64(len(signatures)), false),
			llvm.ConstArray(c.dataPtrType, signatures),
			c.ctx.ConstStruct(wrappers, false),
		}, false)
		global = llvm.AddGlobal(c.mod, globalValue.Type(), globalName)
		global.SetInitializer(globalValue)
		global.SetGlobalConstant(true)
		global.SetUnnamedAddr(true)
		global.SetLinkage(llvm.LinkOnceODRLinkage)
	}
	return global
}

// getMethodSignatureName returns a unique name (that can be used as the name of
// a global) for the given method.
func (c *context) getMethodSignatureName(method *types.Func) string {
	name := method.Name()
	var prefix string
	if token.IsExported(method.Name()) {
		prefix = "reflect/methods."
	} else {
		prefix = method.Type().(*types.Signature).Recv().Pkg().Path() + ".$methods."
	}
	signature, _ := c.getTypeCodeName(method.Type())
	return prefix + name + ":" + signature
}

// getMethodSignature returns a global variable which is a reference to an
// external *i8 indicating the indicating the signature of this method. It is
// used during the interface lowering pass.
func (c *context) getMethodSignature(method *types.Func) llvm.Value {
	globalName := c.getMethodSignatureName(method)
	signatureGlobal := c.mod.NamedGlobal(globalName)
	if signatureGlobal.IsNil() {
		// TODO: put something useful in these globals, such as the method
		// signature.
		signatureGlobal = llvm.AddGlobal(c.mod, c.i8, globalName)
		signatureGlobal.SetInitializer(llvm.ConstInt(c.i8, 0, false))
		signatureGlobal.SetLinkage(llvm.LinkOnceODRLinkage)
		signatureGlobal.SetGlobalConstant(true)
		signatureGlobal.SetAlignment(1)
	}
	return signatureGlobal
}

// createTypeAssert will emit the code for a typeassert, used in if statements
// and in type switches (Go SSA does not have type switches, only if/else
// chains). Note that even though the Go SSA does not contain type switches,
// LLVM will recognize the pattern and make it a real switch in many cases.
//
// Type asserts on concrete types are trivial: just compare type numbers. Type
// asserts on interfaces are more difficult, see the comments in the function.
func (b *builder) createTypeAssert(expr *ssa.TypeAssert) llvm.Value {
	itf := b.getValue(expr.X, getPos(expr))
	assertedType := b.getLLVMType(expr.AssertedType)

	actualTypeNum := b.CreateExtractValue(itf, 0, "interface.type")
	var commaOk llvm.Value

	if intf, ok := expr.AssertedType.Underlying().(*types.Interface); ok {
		if intf.Empty() {
			// intf is the empty interface => no methods
			commaOk = b.CreateIsNotNull(actualTypeNum, "typeassert.ok")
		} else {
			// Type assert on an interface type with methods.
			// Create a call to a declared-but-not-defined function that will
			// be lowered by the interface lowering pass into a type-ID
			// comparison chain.
			commaOk = b.createInterfaceTypeAssert(intf, actualTypeNum)
		}
	} else {
		baseType := types.Unalias(expr.AssertedType)
		pointerDepth := 0
		for {
			ptr, ok := baseType.(*types.Pointer)
			if !ok {
				break
			}
			baseType = types.Unalias(ptr.Elem())
			pointerDepth++
		}
		// getTypeCode emits pointer descriptors with basic, named, and interface types.
		var useTypeID bool
		switch baseType.(type) {
		case *types.Basic, *types.Named, *types.Interface:
			useTypeID = pointerDepth < compileopts.MaxTypePointerDepth
		}
		if useTypeID {
			name, _ := b.getTypeCodeName(expr.AssertedType)
			globalName := "reflect/types.typeid:" + name
			assertedTypeCodeGlobal := b.mod.NamedGlobal(globalName)
			if assertedTypeCodeGlobal.IsNil() {
				assertedTypeCodeGlobal = llvm.AddGlobal(b.mod, b.i8, globalName)
				assertedTypeCodeGlobal.SetGlobalConstant(true)
			}
			commaOk = b.createRuntimeCall("typeAssert", []llvm.Value{actualTypeNum, assertedTypeCodeGlobal}, "typecode")
		} else {
			assertedTypeCode := b.getTypeCode(expr.AssertedType)
			commaOk = b.CreateICmp(llvm.IntEQ, actualTypeNum, assertedTypeCode, "typecode")
		}
	}

	// Add 2 new basic blocks (that should get optimized away): one for the
	// 'ok' case and one for all instructions following this type assert.
	// This is necessary because we need to insert the casted value or the
	// nil value based on whether the assert was successful. Casting before
	// this check tells LLVM that it can use this value and may
	// speculatively dereference pointers before the check. This can lead to
	// a miscompilation resulting in a segfault at runtime.
	// Additionally, this is even required by the Go spec: a failed
	// typeassert should return a zero value, not an incorrectly casted
	// value.

	prevBlock := b.GetInsertBlock()
	okBlock := b.insertBasicBlock("typeassert.ok")

	if expr.CommaOk {
		nextBlock := b.insertBasicBlock("typeassert.next")
		b.currentBlockInfo.exit = nextBlock
		if b.isIndirectAggregate(assertedType) {
			resultType := b.getLLVMType(expr.Type())
			result := b.createIndirectStorage(resultType, "typeassert.result")
			b.zeroIndirectStorage(result, resultType)
			b.CreateCondBr(commaOk, okBlock, nextBlock)

			b.SetInsertPointAtEnd(okBlock)
			valuePtr := b.extractValuePointerFromInterface(itf)
			b.copyIndirectAggregate(b.CreateStructGEP(resultType, result, 0, ""), valuePtr, assertedType)
			b.CreateBr(nextBlock)

			b.SetInsertPointAtEnd(nextBlock)
			b.CreateStore(commaOk, b.CreateStructGEP(resultType, result, 1, ""))
			return result
		}
		b.CreateCondBr(commaOk, okBlock, nextBlock)

		// Retrieve the value from the interface if the type assert was
		// successful.
		b.SetInsertPointAtEnd(okBlock)
		var valueOk llvm.Value
		if _, ok := expr.AssertedType.Underlying().(*types.Interface); ok {
			// Type assert on interface type. Easy: just return the same
			// interface value.
			valueOk = itf
		} else {
			// Type assert on concrete type. Extract the underlying type from
			// the interface (but only after checking it matches).
			valueOk = b.extractValueFromInterface(itf, assertedType)
		}
		b.CreateBr(nextBlock)

		// Continue after the if statement.
		b.SetInsertPointAtEnd(nextBlock)
		phi := b.CreatePHI(assertedType, "typeassert.value")
		phi.AddIncoming([]llvm.Value{llvm.ConstNull(assertedType), valueOk}, []llvm.BasicBlock{prevBlock, okBlock})

		tuple := b.ctx.ConstStruct([]llvm.Value{llvm.Undef(assertedType), llvm.Undef(b.i1)}, false) // create empty tuple
		tuple = b.CreateInsertValue(tuple, phi, 0, "")                                              // insert value
		tuple = b.CreateInsertValue(tuple, commaOk, 1, "")                                          // insert 'comma ok' boolean
		return tuple
	} else {
		// Type assert without comma-ok. If it fails, panic.
		faultBlock := b.getInterfaceAssertBlock()
		b.currentBlockInfo.exit = okBlock
		b.CreateCondBr(commaOk, okBlock, faultBlock)

		// OK: extract the value from the interface.
		b.SetInsertPointAtEnd(okBlock)
		if _, ok := expr.AssertedType.Underlying().(*types.Interface); ok {
			return itf
		}
		return b.extractValueFromInterface(itf, assertedType)
	}
}

func (b *builder) getInterfaceAssertBlock() llvm.BasicBlock {
	if !b.interfaceAssertBlock.IsNil() {
		return b.interfaceAssertBlock
	}
	savedBlock := b.GetInsertBlock()
	block := b.ctx.AddBasicBlock(b.llvmFn, "typeassert.throw")
	b.interfaceAssertBlock = block
	b.SetInsertPointAtEnd(block)
	b.inFaultBlock = true
	if b.hasDeferFrame() {
		b.createFaultCheckpoint()
	}
	b.createRuntimeInvoke("interfaceTypeAssert", []llvm.Value{b.i1False}, "")
	b.createUnwindReturnOrUnreachable()
	b.inFaultBlock = false
	b.SetInsertPointAtEnd(savedBlock)
	return block
}

// getMethodsString returns a string to be used in the "tinygo-methods" string
// attribute for interface functions.
func (c *context) getMethodsString(itf *types.Interface) string {
	methods := make([]string, itf.NumMethods())
	for i := range methods {
		methods[i] = c.getMethodSignatureName(itf.Method(i))
	}
	return strings.Join(methods, "; ")
}

// getMethodSetValue creates the method set struct value for a list of methods.
func (c *context) getMethodSetValue(owner types.Type, methods []*types.Func) llvm.Value {
	// Create a sorted list of methods.
	type methodRef struct {
		signatureName string
		metadataName  string
		name          string
		pkgPath       string
		pkgName       string
		signature     llvm.Value
		methodType    llvm.Value
		callType      *types.Signature
		method        *types.Func
	}
	var refs []methodRef
	_, ownerIsInterface := owner.Underlying().(*types.Interface)
	for _, method := range methods {
		name := method.Name()
		var pkgPath, pkgName string
		if !token.IsExported(name) {
			pkgPath = method.Pkg().Path()
			pkgName = method.Pkg().Name()
		}
		s, _ := c.getTypeCodeName(method.Type())
		signatureName := name
		if pkgPath != "" {
			signatureName = pkgPath + "." + name
		}
		metadataName := signatureName + ":" + s
		globalName := "reflect/types.signature:" + metadataName
		value := c.mod.NamedGlobal(globalName)
		if value.IsNil() {
			value = llvm.AddGlobal(c.mod, c.i8, globalName)
			value.SetInitializer(llvm.ConstNull(c.i8))
			value.SetGlobalConstant(true)
			value.SetLinkage(llvm.LinkOnceODRLinkage)
			value.SetAlignment(1)
			if c.Debug {
				file := c.getDIFile("<Go type>")
				diglobal := c.dibuilder.CreateGlobalVariableExpression(file, llvm.DIGlobalVariableExpression{
					Name:        globalName,
					File:        file,
					Line:        1,
					Type:        c.getDIType(types.Typ[types.Uint8]),
					LocalToUnit: false,
					Expr:        c.dibuilder.CreateExpression(nil),
					AlignInBits: 8,
				})
				value.AddMetadata(0, diglobal)
			}
		}
		reflectedType := method.Type().(*types.Signature)
		if !ownerIsInterface {
			signature := method.Type().(*types.Signature)
			c.getReflectDynamicMethodWrapper(signature)
			params := make([]*types.Var, 0, signature.Params().Len()+1)
			params = append(params, types.NewVar(token.NoPos, nil, "", owner))
			for param := range signature.Params().Variables() {
				params = append(params, param)
			}
			reflectedType = types.NewSignatureType(
				nil,
				nil,
				nil,
				types.NewTuple(params...),
				signature.Results(),
				signature.Variadic(),
			)
		}
		refs = append(refs, methodRef{
			signatureName: signatureName,
			metadataName:  metadataName,
			name:          name,
			pkgPath:       pkgPath,
			pkgName:       pkgName,
			signature:     value,
			methodType:    c.getTypeCode(reflectedType),
			callType:      reflectedType,
			method:        method,
		})
		if ownerIsInterface {
			c.getReflectDynamicMethodWrapper(reflectedType)
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		return refs[i].signatureName < refs[j].signatureName
	})

	var signatures, names, methodTypes, functions []llvm.Value
	var methodSelections *types.MethodSet
	if !ownerIsInterface {
		methodSelections = c.program.MethodSets.MethodSet(owner)
	}
	for _, ref := range refs {
		signatures = append(signatures, ref.signature)
		names = append(names, c.getMethodNameGlobal(ref.metadataName, ref.pkgPath, ref.pkgName, ref.name))
		methodTypes = append(methodTypes, ref.methodType)
		function := llvm.ConstInt(c.uintptrType, 0, false)
		if methodSelections != nil {
			for selection := range methodSelections.Methods() {
				if selection.Obj() != ref.method {
					continue
				}
				llvmFn := c.getReflectMethodFunction(c.program.MethodValue(selection), ref.callType)
				function = llvm.ConstPtrToInt(llvmFn, c.uintptrType)
				break
			}
		}
		functions = append(functions, function)
	}

	return c.ctx.ConstStruct([]llvm.Value{
		llvm.ConstInt(c.uintptrType, uint64(len(refs)), false),
		llvm.ConstArray(c.dataPtrType, signatures),
		llvm.ConstArray(c.dataPtrType, names),
		llvm.ConstArray(c.dataPtrType, methodTypes),
		llvm.ConstArray(c.uintptrType, functions),
	}, false)
}

func (c *context) getMethodExpressionFunction(fn *ssa.Function) llvm.Value {
	if fn.Signature.Recv() != nil || !strings.HasSuffix(fn.Name(), "$thunk") {
		return llvm.Value{}
	}
	obj, ok := fn.Object().(*types.Func)
	if !ok || isGenericMethod(obj) || fn.Signature.Params().Len() == 0 {
		return llvm.Value{}
	}
	// markReflectMethodUseFor skips the reflect package, so only the thunk can
	// carry the retention marker. These thunks differ from the method set entry.
	if obj.Pkg() != nil && obj.Pkg().Path() == "reflect" && isReflectMethodLookup(obj.Name()) {
		return llvm.Value{}
	}
	receiver := fn.Signature.Params().At(0).Type()
	if types.IsInterface(receiver) {
		return llvm.Value{}
	}
	selection := c.program.MethodSets.MethodSet(receiver).Lookup(obj.Pkg(), obj.Name())
	if selection == nil {
		return llvm.Value{}
	}
	method := c.program.MethodValue(selection)
	if method == nil {
		return llvm.Value{}
	}
	return c.getReflectMethodFunction(method, fn.Signature)
}

func (c *context) getReflectMethodFunction(method *ssa.Function, sig *types.Signature) llvm.Value {
	methodType, methodFn := c.getFunction(method)
	wrapperType := c.getLLVMFunctionType(sig)
	exported := c.getFunctionInfo(method).isExported()
	from := c.getFunctionABI(sig, false)
	to := c.getFunctionABI(method.Signature, exported)
	// Method calls budget the receiver separately from the other parameters.
	sameABI := methodType == wrapperType && from.indirectResult == to.indirectResult
	for i, param := range from.params {
		sameABI = sameABI && param.indirect == to.params[i].indirect
	}
	if sameABI {
		return methodFn
	}

	sigName, _ := c.getTypeCodeName(sig)
	name := "reflect/method:" + c.getFunctionInfo(method).linkName + ":" + sigName
	if wrapper := c.mod.NamedFunction(name); !wrapper.IsNil() {
		return wrapper
	}
	wrapper := llvm.AddFunction(c.mod, name, wrapperType)
	wrapper.SetLinkage(llvm.LinkOnceODRLinkage)
	c.addStandardAttributes(wrapper)
	b := builder{context: c, Builder: c.mod.NewBuilder()}
	defer b.Builder.Dispose()
	b.SetInsertPointAtEnd(c.ctx.AddBasicBlock(wrapper, "entry"))

	params := wrapper.Params()
	var args []llvm.Value
	var resultPtr llvm.Value
	if from.indirectResult {
		resultPtr, params = params[0], params[1:]
		if to.indirectResult {
			args = append(args, resultPtr)
		}
	}
	for i, param := range from.params {
		target := to.params[i]
		if param.indirect {
			ptr := params[0]
			params = params[1:]
			if target.indirect {
				args = append(args, ptr)
			} else {
				args = append(args, b.expandFormalParam(b.CreateLoad(param.llvmType, ptr, ""))...)
			}
			continue
		}
		count := len(c.expandDirectFormalParamType(param.llvmType, "", nil))
		fields := params[:count]
		params = params[count:]
		if target.indirect {
			ptr := b.CreateAlloca(param.llvmType, "arg")
			b.CreateStore(b.collapseFormalParam(param.llvmType, fields), ptr)
			args = append(args, ptr)
		} else {
			args = append(args, fields...)
		}
	}
	if !exported {
		args = append(args, params[0])
	}
	result := b.CreateCall(methodType, methodFn, args, "")
	result.SetInstructionCallConv(methodFn.FunctionCallConv())
	switch {
	case from.indirectResult:
		if !to.indirectResult {
			b.CreateStore(result, resultPtr)
		}
		b.CreateRetVoid()
	case methodType.ReturnType() == c.void:
		b.CreateRetVoid()
	default:
		b.CreateRet(result)
	}
	return wrapper
}

func (c *context) getMethodNameGlobal(identity, pkgPath, pkgName, name string) llvm.Value {
	globalName := "reflect/types.methodname:" + identity
	global := c.mod.NamedGlobal(globalName)
	if !global.IsNil() {
		return global
	}
	value := c.ctx.ConstString(pkgPath+"\x00"+pkgName+"\x00"+name+"\x00", false)
	global = llvm.AddGlobal(c.mod, value.Type(), globalName)
	global.SetInitializer(value)
	global.SetGlobalConstant(true)
	global.SetLinkage(llvm.LinkOnceODRLinkage)
	global.SetAlignment(1)
	global.SetUnnamedAddr(true)
	return global
}

// getInvokeFunction returns the thunk to call the given interface method. The
// thunk is declared, not defined: it will be defined by the interface lowering
// pass.
func (c *context) getInvokeFunction(instr *ssa.CallCommon) llvm.Value {
	fnName := c.getInvokeFunctionName(instr)
	llvmFn := c.mod.NamedFunction(fnName)
	if llvmFn.IsNil() {
		sig := instr.Method.Type().(*types.Signature)
		var paramTuple []*types.Var
		for v := range sig.Params().Variables() {
			paramTuple = append(paramTuple, v)
		}
		paramTuple = append(paramTuple, types.NewVar(token.NoPos, nil, "$typecode", types.Typ[types.UnsafePointer]))
		llvmFnType := c.getLLVMFunctionType(types.NewSignatureType(sig.Recv(), nil, nil, types.NewTuple(paramTuple...), sig.Results(), false))
		llvmFn = llvm.AddFunction(c.mod, fnName, llvmFnType)
		c.addStandardDeclaredAttributes(llvmFn)
		c.addInvokeParamAttributes(llvmFn, c.getInterfaceFunctionABI(sig))
		_, indirect := c.hasIndirectResult(sig)
		stub := &llvmutil.InterfaceStub{
			Methods:        c.getMethodsString(instr.Value.Type().Underlying().(*types.Interface)),
			Invoke:         c.getMethodSignatureName(instr.Method),
			IndirectResult: indirect,
		}
		stub.Apply(llvmFn)
	}
	return llvmFn
}

// addInvokeParamAttributes marks the indirect params of an interface method
// thunk like those of the methods it calls (see paramIsReadonly).
func (c *context) addInvokeParamAttributes(llvmFn llvm.Value, abi functionABI) {
	index := 1
	if abi.indirectResult {
		llvmFn.AddAttributeAtIndex(index, c.nocapture)
		index++
	}
	for _, param := range abi.params {
		if !param.indirect {
			index += len(c.expandDirectFormalParamType(param.llvmType, "", nil))
			continue
		}
		llvmFn.AddAttributeAtIndex(index, c.nocapture)
		llvmFn.AddAttributeAtIndex(index, c.ctx.CreateEnumAttribute(llvm.AttributeKindID("readonly"), 0))
		index++
	}
}

func (c *context) getInvokeFunctionName(instr *ssa.CallCommon) string {
	s, _ := c.getTypeCodeName(instr.Value.Type().Underlying())
	return s + "." + instr.Method.Name() + "$invoke"
}

// createInterfaceTypeAssert creates a call to a declared-but-not-defined
// $typeassert function for the given interface. This function will be defined
// by the interface lowering pass as a type-ID comparison chain, avoiding the
// need for runtime.typeImplementsMethodSet at compile time.
func (b *builder) createInterfaceTypeAssert(intf *types.Interface, actualType llvm.Value) llvm.Value {
	s, _ := b.getTypeCodeName(intf)
	fnName := s + ".$typeassert"
	llvmFn := b.mod.NamedFunction(fnName)
	if llvmFn.IsNil() {
		llvmFnType := llvm.FunctionType(b.i1, []llvm.Type{b.dataPtrType}, false)
		llvmFn = llvm.AddFunction(b.mod, fnName, llvmFnType)
		b.addStandardDeclaredAttributes(llvmFn)
		stub := &llvmutil.InterfaceStub{Methods: b.getMethodsString(intf)}
		stub.Apply(llvmFn)
	}
	return b.CreateCall(llvmFn.GlobalValueType(), llvmFn, []llvm.Value{actualType}, "")
}

// getInterfaceInvokeWrapper returns a wrapper for the given method so it can be
// invoked from an interface. The wrapper takes in a pointer to the underlying
// value, dereferences or unpacks it if necessary, and calls the real method.
// If the method to wrap has a pointer receiver, no wrapping is necessary and
// the function is returned directly.
func (c *context) getInterfaceInvokeWrapper(fn *ssa.Function, llvmFnType llvm.Type, llvmFn llvm.Value) llvm.Value {
	wrapperName := llvmFn.Name() + "$invoke"
	wrapper := c.mod.NamedFunction(wrapperName)
	if !wrapper.IsNil() {
		// Wrapper already created. Return it directly.
		return wrapper
	}

	exported := c.getFunctionInfo(fn).isExported()
	abi := c.getFunctionABI(fn.Signature, exported)
	if exported {
		internalABI := c.getFunctionABI(fn.Signature, false)
		var abiError string
		if aggregateValueCountExceeds(internalABI.resultType, maxDirectAggregateValues) {
			abiError = fmt.Sprintf("exported method %s with a large aggregate result cannot be called through an interface", fn.RelString(nil))
		}
		if abiError == "" {
			// The context, the type code and the receiver are also parameters.
			count := uint64(3)
			if aggregateValueCountExceeds(internalABI.resultType, 1) {
				count++
			}
			for _, param := range internalABI.params[1:] {
				count += param.leafCount
			}
			if count > maxFunctionParams {
				abiError = fmt.Sprintf("exported method %s has too many parameters to be called through an interface", fn.RelString(nil))
			}
		}
		if abiError != "" {
			resultType := internalABI.resultType
			var paramTypes []llvm.Type
			if internalABI.indirectResult {
				paramTypes = append(paramTypes, c.dataPtrType)
				resultType = c.void
			}
			paramTypes = append(paramTypes, c.dataPtrType)
			for _, param := range internalABI.params[1:] {
				if param.indirect {
					paramTypes = append(paramTypes, c.dataPtrType)
					continue
				}
				for _, info := range c.expandDirectFormalParamType(param.llvmType, "", nil) {
					paramTypes = append(paramTypes, info.llvmType)
				}
			}
			paramTypes = append(paramTypes, c.dataPtrType)
			wrapper = llvm.AddFunction(c.mod, wrapperName, llvm.FunctionType(resultType, paramTypes, false))
			c.addStandardDeclaredAttributes(wrapper)
			if c.Debug {
				pos := c.program.Fset.Position(fn.Pos())
				c.attachDebugInfoDeclarationRaw(fn, wrapper, "$invoke", pos.Filename, pos.Line)
			}
			wrapper.AddFunctionAttr(c.ctx.CreateStringAttribute("tinygo-interface-abi-error", abiError))
			return wrapper
		}
		if internalABI.indirectResult || slices.ContainsFunc(internalABI.params[1:], func(p functionABIParam) bool { return p.indirect }) {
			return c.createExportedInvokeWrapper(fn, wrapperName, internalABI, llvmFnType, llvmFn)
		}
	}

	// Get the expanded receiver type.
	receiverType := abi.params[0].llvmType
	var expandedReceiverType []llvm.Type
	receiverIndirect := abi.params[0].indirect
	var receiverInfos []paramInfo
	if receiverIndirect {
		receiverInfos = []paramInfo{{llvmType: c.dataPtrType}}
	} else {
		receiverInfos = c.expandDirectFormalParamType(receiverType, "", nil)
	}
	for _, info := range receiverInfos {
		expandedReceiverType = append(expandedReceiverType, info.llvmType)
	}

	// Does this method even need any wrapping?
	if len(expandedReceiverType) == 1 && receiverType.TypeKind() == llvm.PointerTypeKind {
		// Nothing to wrap.
		// Casting a function signature to a different signature and calling it
		// with a receiver pointer bitcasted to *i8 (as done in calls on an
		// interface) is hopefully a safe (defined) operation.
		return llvmFn
	}

	// create wrapper function
	resultOffset := 0
	if abi.indirectResult {
		resultOffset = 1
	}
	fnParamTypes := llvmFnType.ParamTypes()
	paramTypes := append(slices.Clone(fnParamTypes[:resultOffset]), c.dataPtrType)
	paramTypes = append(paramTypes, fnParamTypes[resultOffset+len(expandedReceiverType):]...)
	wrapFnType := llvm.FunctionType(llvmFnType.ReturnType(), paramTypes, false)
	wrapper = llvm.AddFunction(c.mod, wrapperName, wrapFnType)
	c.addStandardAttributes(wrapper)

	wrapper.SetLinkage(llvm.LinkOnceODRLinkage)
	wrapper.SetUnnamedAddr(true)

	// Create a new builder just to create this wrapper.
	b := builder{
		context: c,
		Builder: c.mod.NewBuilder(),
	}
	defer b.Builder.Dispose()

	// set up IR builder
	block := b.ctx.AddBasicBlock(wrapper, "entry")
	b.SetInsertPointAtEnd(block)

	// add debug info if needed
	if c.Debug {
		pos := c.program.Fset.Position(fn.Pos())
		difunc := c.attachDebugInfoRaw(fn, wrapper, "$invoke", pos.Filename, pos.Line)
		b.SetCurrentDebugLocation(uint(pos.Line), uint(pos.Column), difunc, llvm.Metadata{})
	}

	wrapperParams := wrapper.Params()
	params := append([]llvm.Value{}, wrapperParams[:resultOffset]...)
	receiverParam := wrapperParams[resultOffset]
	if receiverIndirect {
		params = append(params, receiverParam)
	} else {
		receiverValue := b.emitPointerUnpack(receiverParam, []llvm.Type{receiverType})[0]
		if b.NeedsStackObjects {
			// The wrapper may be inlined, ending the interface root at this load.
			b.stackChainAlloca = b.CreateAlloca(b.i8, "stackalloc")
			b.trackValue(receiverValue)
		}
		params = append(params, b.expandFormalParam(receiverValue)...)
	}
	params = append(params, wrapperParams[resultOffset+1:]...)
	if llvmFnType.ReturnType() == b.void {
		b.CreateCall(llvmFnType, llvmFn, params, "")
		b.CreateRetVoid()
	} else {
		ret := b.CreateCall(llvmFnType, llvmFn, params, "ret")
		b.CreateRet(ret)
	}

	return wrapper
}

// createExportedInvokeWrapper wraps an exported method that takes or returns an
// aggregate directly, while interface calls pass it by pointer.
func (c *context) createExportedInvokeWrapper(fn *ssa.Function, wrapperName string, abi functionABI, llvmFnType llvm.Type, llvmFn llvm.Value) llvm.Value {
	resultType := abi.resultType
	var paramTypes []llvm.Type
	if abi.indirectResult {
		paramTypes = append(paramTypes, c.dataPtrType)
		resultType = c.ctx.VoidType()
	}
	paramTypes = append(paramTypes, c.dataPtrType)
	for _, param := range abi.params[1:] {
		if param.indirect {
			paramTypes = append(paramTypes, c.dataPtrType)
			continue
		}
		for _, info := range c.expandDirectFormalParamType(param.llvmType, "", nil) {
			paramTypes = append(paramTypes, info.llvmType)
		}
	}
	paramTypes = append(paramTypes, c.dataPtrType) // context
	wrapper := llvm.AddFunction(c.mod, wrapperName, llvm.FunctionType(resultType, paramTypes, false))
	c.addStandardAttributes(wrapper)
	wrapper.SetLinkage(llvm.LinkOnceODRLinkage)
	wrapper.SetUnnamedAddr(true)

	b := builder{
		context: c,
		Builder: c.ctx.NewBuilder(),
	}
	defer b.Builder.Dispose()
	if c.Debug {
		pos := c.program.Fset.Position(fn.Pos())
		difunc := c.attachDebugInfoRaw(fn, wrapper, "$invoke", pos.Filename, pos.Line)
		b.SetCurrentDebugLocation(uint(pos.Line), uint(pos.Column), difunc, llvm.Metadata{})
	}
	b.SetInsertPointAtEnd(b.ctx.AddBasicBlock(wrapper, "entry"))

	incoming := wrapper.Params()
	var returnPtr llvm.Value
	if abi.indirectResult {
		returnPtr, incoming = incoming[0], incoming[1:]
	}
	receiver := b.emitPointerUnpack(incoming[0], []llvm.Type{abi.params[0].llvmType})[0]
	if b.NeedsStackObjects {
		// The wrapper may be inlined, ending the caller's roots at these loads.
		b.stackChainAlloca = b.CreateAlloca(b.i8, "stackalloc")
		b.trackValue(receiver)
	}
	incoming = incoming[1:]
	args := b.expandFormalParam(receiver)
	for _, param := range abi.params[1:] {
		if param.indirect {
			value := b.CreateLoad(param.llvmType, incoming[0], "")
			if b.NeedsStackObjects {
				b.trackValue(value)
			}
			args = append(args, b.expandFormalParam(value)...)
			incoming = incoming[1:]
			continue
		}
		n := len(c.expandDirectFormalParamType(param.llvmType, "", nil))
		args = append(args, incoming[:n]...)
		incoming = incoming[n:]
	}

	ret := b.CreateCall(llvmFnType, llvmFn, args, "")
	switch {
	case abi.indirectResult:
		b.CreateStore(ret, returnPtr)
		b.CreateRetVoid()
	case llvmFnType.ReturnType().TypeKind() == llvm.VoidTypeKind:
		b.CreateRetVoid()
	default:
		b.CreateRet(ret)
	}
	return wrapper
}
