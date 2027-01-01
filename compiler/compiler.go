package compiler

import (
	"debug/dwarf"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"math/bits"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"github.com/tinygo-org/tinygo/loader"
	"github.com/tinygo-org/tinygo/src/tinygo"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/types/typeutil"
	"tinygo.org/x/go-llvm"
)

func init() {
	llvm.InitializeAllTargets()
	llvm.InitializeAllTargetMCs()
	llvm.InitializeAllTargetInfos()
	llvm.InitializeAllAsmParsers()
	llvm.InitializeAllAsmPrinters()
}

// Config is the configuration for the compiler. Most settings should be copied
// directly from compileopts.Config, it recreated here to decouple the compiler
// package a bit and because it makes caching easier.
//
// This struct can be used for caching: if one of the flags here changes the
// code must be recompiled.
type Config struct {
	// Target and output information.
	Triple          string
	CPU             string
	Features        string
	ABI             string
	GOOS            string
	GOARCH          string
	BuildMode       string
	CodeModel       string
	RelocationModel string
	SpeedLevel      int
	SizeLevel       int
	TinyGoVersion   string // for llvm.ident
	TrimPath        bool

	// Various compiler options that determine how code is generated.
	Scheduler          string
	AutomaticStackSize bool
	DefaultStackSize   uint64
	MaxStackAlloc      uint64
	LargeStack         bool
	NeedsStackObjects  bool
	Debug              bool // Whether to emit debug information in the LLVM module.
	Optimized          bool // Whether LLVM optimizations run, recorded in debug info.
	Nobounds           bool // Whether to skip bounds checks
	PanicStrategy      string
	PanicUnwind        string
}

// context contains function-independent data that should still be
// available while compiling every function. It is not strictly read-only, but
// must not contain function-dependent data such as an IR builder.
type context struct {
	*Config
	captureStores               map[*ssa.Alloc]*ssa.Store          // see capture.go
	closureSites                map[*ssa.Function]*ssa.MakeClosure // see capture.go
	dumpSSA                     bool
	mod                         llvm.Module
	ctx                         llvm.Context
	dibuilder                   *llvm.DIBuilder
	cu                          llvm.Metadata
	difiles                     map[string]llvm.Metadata
	ditypes                     map[types.Type]llvm.Metadata
	llvmTypes                   typeutil.Map
	interfaceTypes              typeutil.Map
	machine                     llvm.TargetMachine
	targetData                  llvm.TargetData
	void, i1, i8, i16, i32, i64 llvm.Type
	i1False, i1True             llvm.Value
	intType                     llvm.Type
	dataPtrType                 llvm.Type // pointer in address space 0
	dataPtrNull, dataPtrUndef   llvm.Value
	funcPtrType                 llvm.Type // pointer in function address space (1 for AVR, 0 elsewhere)
	funcPtrAddrSpace            int
	uintptrType                 llvm.Type
	uintptrZero                 llvm.Value
	maxLen                      uint64
	nocapture                   llvm.Attribute // captures(none)
	standardAttrs               llvmutil.StandardAttributes
	ptrBits                     int
	ptrAlign                    int
	program                     *ssa.Program
	diagnostics                 []error
	functionInfos               map[*ssa.Function]*functionInfo
	globalInfos                 map[*ssa.Global]globalInfo
	pragmaErrors                map[*ast.Comment]bool
	callProperties              map[*ssa.Function]functionCallProperties
	rangeFuncSizes              map[*ssa.Function]int // see inlinedSize
	asyncifyCatchers            map[llvm.Type]llvm.Value
	directCatchers              map[llvm.Value]llvm.Value
	indirectCatchers            map[llvm.Type]llvm.Value
	asyncifyReplays             map[llvm.Type]llvm.Value
	functionABIs                map[functionABIKey]functionABI
	astComments                 map[string]astGlobalInfo
	fileLinknames               map[*ast.File]map[string][]*ast.Comment
	cgoImportDynamic            map[string]string // //go:cgo_import_dynamic local name -> remote symbol
	embedGlobals                map[string][]*loader.EmbedFile
	memCmpByType                typeutil.Map
	memCmpStructs               map[string]*memCmpStruct
	pkg                         *types.Package
	loaderPkg                   *loader.Package // current package being compiled (for AST access)
	packageDir                  string          // directory for this package
	runtimePkg                  *types.Package
	localTypeNames              typeutil.Map // *types.Named (synthetic local from generic instantiation) -> string
}

// newContext returns a new compiler context ready for use, most
// importantly with a newly created LLVM context and module.
func newContext(moduleName string, machine llvm.TargetMachine, config *Config, dumpSSA bool) *context {
	c := &context{
		Config:           config,
		dumpSSA:          dumpSSA,
		difiles:          make(map[string]llvm.Metadata),
		ditypes:          make(map[types.Type]llvm.Metadata),
		machine:          machine,
		targetData:       machine.CreateTargetData(),
		functionInfos:    map[*ssa.Function]*functionInfo{},
		globalInfos:      map[*ssa.Global]globalInfo{},
		pragmaErrors:     map[*ast.Comment]bool{},
		callProperties:   map[*ssa.Function]functionCallProperties{},
		rangeFuncSizes:   map[*ssa.Function]int{},
		asyncifyCatchers: map[llvm.Type]llvm.Value{},
		directCatchers:   map[llvm.Value]llvm.Value{},
		indirectCatchers: map[llvm.Type]llvm.Value{},
		asyncifyReplays:  map[llvm.Type]llvm.Value{},
		functionABIs:     map[functionABIKey]functionABI{},
		astComments:      map[string]astGlobalInfo{},
		fileLinknames:    map[*ast.File]map[string][]*ast.Comment{},
		cgoImportDynamic: map[string]string{},
		memCmpStructs:    map[string]*memCmpStruct{},
	}

	c.ctx = llvm.NewContext()
	c.void = c.ctx.VoidType()
	c.i1 = c.ctx.Int1Type()
	c.i8 = c.ctx.Int8Type()
	c.i16 = c.ctx.Int16Type()
	c.i32 = c.ctx.Int32Type()
	c.i64 = c.ctx.Int64Type()
	c.i1False = llvm.ConstNull(c.i1)
	c.i1True = llvm.ConstAllOnes(c.i1)
	c.mod = c.ctx.NewModule(moduleName)
	c.mod.SetTarget(compileopts.LLVMTriple(config.Triple))
	c.mod.SetDataLayout(c.targetData.String())
	if c.Debug {
		c.dibuilder = llvm.NewDIBuilder(c.mod)
	}

	c.dataPtrType = llvm.PointerType(c.i8, 0)
	c.dataPtrNull = llvm.ConstNull(c.dataPtrType)
	c.dataPtrUndef = llvm.Undef(c.dataPtrType)
	c.nocapture = c.ctx.CreateEnumAttribute(llvm.AttributeKindID(llvmutil.NoCaptureAttrName()), 0)
	c.standardAttrs = llvmutil.FunctionAttributes{
		SizeLevel: c.SizeLevel,
		CPU:       c.CPU,
		Features:  c.Features,
		Triple:    c.Triple,
	}.Create(c.ctx)

	c.ptrBits = c.targetData.PointerSize() * 8
	c.ptrAlign = c.targetData.ABITypeAlignment(c.dataPtrType)
	c.uintptrType = c.ctx.IntType(c.ptrBits)
	c.uintptrZero = llvm.ConstNull(c.uintptrType)

	switch c.ptrBits {
	case 8, 16:
		c.intType = c.i32
		c.maxLen = 1<<c.ptrBits - 1
	case 32:
		c.intType = c.i32
		c.maxLen = math.MaxInt32
	case 64:
		c.intType = c.i64
		c.maxLen = math.MaxInt64
	default:
		panic("unknown pointer size")
	}

	dummyFuncType := llvm.FunctionType(c.void, nil, false)
	dummyFunc := llvm.AddFunction(c.mod, "tinygo.dummy", dummyFuncType)
	c.funcPtrAddrSpace = dummyFunc.Type().PointerAddressSpace()
	c.funcPtrType = dummyFunc.Type()
	dummyFunc.EraseFromParentAsFunction()

	return c
}

// builder contains all information relevant to build a single function.
type builder struct {
	*context
	llvm.Builder
	fn                 *ssa.Function
	llvmFnType         llvm.Type
	llvmFn             llvm.Value
	info               *functionInfo
	locals             map[ssa.Value]llvm.Value // local variables
	indirectValues     map[ssa.Value]llvm.Value
	indirectReturn     llvm.Value
	keepAlive          []llvm.Value // indirect storage loaded by the current instruction
	blockInfo          []blockInfo
	currentBlock       *ssa.BasicBlock
	currentBlockInfo   *blockInfo
	tarjanStack        []uint
	tarjanIndex        uint
	phis               []phiNode
	deferPtr           llvm.Value
	deferFrame         llvm.Value
	stackChainAlloca   llvm.Value
	landingpad         llvm.BasicBlock
	unwindReturn       llvm.BasicBlock
	asyncifyCatchIndex int
	difunc             llvm.Metadata
	dilocals           map[*types.Var]llvm.Metadata
	debugSlots         map[*types.Var]llvm.Value // stack copies of locals at -opt=0
	allocVars          map[*ssa.Alloc]*types.Var // locals that live in memory, for debug info
	memoryVars         map[*types.Var]bool
	initInlinedAt      llvm.Metadata            // fake inlinedAt position
	initPseudoFuncs    map[string]llvm.Metadata // fake "inlined" functions for proper init debug locations
	allDeferFuncs      []any
	deferFuncs         map[*ssa.Function]int
	deferInvokeFuncs   map[string]int
	deferClosureFuncs  map[*ssa.Function]int
	deferExprFuncs     map[ssa.Value]int
	selectRecvBuf      map[*ssa.Select]llvm.Value
	mapNextBuf         map[*ssa.Next]mapNextBuf
	deferBuiltinFuncs  map[ssa.Value]deferBuiltin
	runningDefers      bool
	loweringBody       bool
	inFaultBlock       bool
	runDefersBlock     []llvm.BasicBlock
	afterDefersBlock   []llvm.BasicBlock

	runtimeAssertBlocks  map[string]llvm.BasicBlock
	interfaceAssertBlock llvm.BasicBlock
}

func newBuilder(c *context, irbuilder llvm.Builder, f *ssa.Function) *builder {
	fnType, fn := c.getFunction(f)
	return &builder{
		context:        c,
		Builder:        irbuilder,
		fn:             f,
		llvmFnType:     fnType,
		llvmFn:         fn,
		info:           c.getFunctionInfo(f),
		locals:         make(map[ssa.Value]llvm.Value),
		indirectValues: make(map[ssa.Value]llvm.Value),
		dilocals:       make(map[*types.Var]llvm.Metadata),
		debugSlots:     make(map[*types.Var]llvm.Value),
	}
}

type blockInfo struct {
	// entry is the LLVM basic block corresponding to the start of this *ssa.Block.
	entry llvm.BasicBlock

	// exit is the LLVM basic block corresponding to the end of this *ssa.Block.
	// It will be different than entry if any of the block's instructions contain internal branches.
	exit llvm.BasicBlock

	// tarjan holds state for applying Tarjan's strongly connected components algorithm to the CFG.
	// This is used by defer.go to determine whether to stack- or heap-allocate defer data.
	tarjan tarjanNode
}

type deferBuiltin struct {
	callName string
	pos      token.Pos
	argTypes []types.Type
	callback int
}

type phiNode struct {
	ssa  *ssa.Phi
	llvm llvm.Value
}

// AddTargetABIFlag adds the "target-abi" flag, which is necessary on RISC-V
// otherwise it will pick one that doesn't match the -mabi Clang flag.
func (c *Config) AddTargetABIFlag(mod llvm.Module) {
	if c.ABI == "" {
		return
	}
	ctx := mod.Context()
	mod.AddNamedMetadataOperand("llvm.module.flags",
		ctx.MDNode([]llvm.Metadata{
			llvm.ConstInt(ctx.Int32Type(), 1, false).ConstantAsMetadata(), // Error on mismatch
			ctx.MDString("target-abi"),
			ctx.MDString(c.ABI),
		}),
	)
}

// NewTargetMachine returns a new llvm.TargetMachine based on the passed-in
// configuration. It is used by the compiler and is needed for machine code
// emission.
func NewTargetMachine(config *Config) (llvm.TargetMachine, error) {
	target, err := llvm.GetTargetFromTriple(config.Triple)
	if err != nil {
		return llvm.TargetMachine{}, err
	}

	var codeModel llvm.CodeModel
	var relocationModel llvm.RelocMode

	switch config.CodeModel {
	case "default":
		codeModel = llvm.CodeModelDefault
	case "tiny":
		codeModel = llvm.CodeModelTiny
	case "small":
		codeModel = llvm.CodeModelSmall
	case "kernel":
		codeModel = llvm.CodeModelKernel
	case "medium":
		codeModel = llvm.CodeModelMedium
	case "large":
		codeModel = llvm.CodeModelLarge
	}

	switch config.RelocationModel {
	case "static":
		relocationModel = llvm.RelocStatic
	case "pic":
		relocationModel = llvm.RelocPIC
	case "dynamicnopic":
		relocationModel = llvm.RelocDynamicNoPic
	}

	machine := target.CreateTargetMachine(config.Triple, config.CPU, config.Features, llvm.CodeGenLevelDefault, relocationModel, codeModel)
	return machine, nil
}

// Sizes returns a types.Sizes appropriate for the given target machine. It
// includes the correct int size and alignment as is necessary for the Go
// typechecker.
func Sizes(machine llvm.TargetMachine) types.Sizes {
	targetData := machine.CreateTargetData()
	defer targetData.Dispose()
	return sizesFromLayout(targetData)
}

func sizesFromLayout(targetData llvm.TargetData) types.Sizes {
	var intWidth int
	if targetData.PointerSize() <= 4 {
		// 8, 16, 32 bits targets
		intWidth = 32
	} else if targetData.PointerSize() == 8 {
		// 64 bits target
		intWidth = 64
	} else {
		panic("unknown pointer size")
	}

	ctx := llvm.NewContext()
	defer ctx.Dispose()
	alignment := func(t llvm.Type) int64 {
		return int64(targetData.ABITypeAlignment(t))
	}
	return &stdSizes{
		IntSize:  int64(intWidth / 8),
		PtrSize:  int64(targetData.PointerSize()),
		PtrAlign: alignment(llvm.PointerType(ctx.Int8Type(), 0)),
		IntAlign: [...]int64{
			1: alignment(ctx.Int8Type()),
			2: alignment(ctx.Int16Type()),
			4: alignment(ctx.Int32Type()),
			8: alignment(ctx.Int64Type()),
		},
		FloatAlign: [...]int64{
			4: alignment(ctx.FloatType()),
			8: alignment(ctx.DoubleType()),
		},
	}
}

// CompilePackage compiles a single package to a LLVM module.
//
// The SSA package must already be built. When packages are compiled
// concurrently, the entire SSA program must be built before compilation starts.
func CompilePackage(moduleName string, pkg *loader.Package, ssaPkg *ssa.Package, machine llvm.TargetMachine, config *Config, dumpSSA bool) (llvm.Module, []error) {
	c := newContext(moduleName, machine, config, dumpSSA)
	c.packageDir = pkg.OriginalDir()
	c.embedGlobals = pkg.EmbedGlobals
	c.pkg = pkg.Pkg
	c.loaderPkg = pkg
	c.runtimePkg = ssaPkg.Prog.ImportedPackage("runtime").Pkg
	c.program = ssaPkg.Prog

	// Assign names to function-local named types before compiling the
	// package, so that types declared in different functions (or in
	// different instantiations of a generic function) do not collide.
	c.scanLocalTypes(ssaPkg)

	// Initialize debug information.
	if c.Debug {
		c.cu = c.dibuilder.CreateCompileUnit(llvm.DICompileUnit{
			// LLVMDWARFSourceLanguage in llvm-c/DebugInfo.h starts at DW_LANG_C89 = 0, so 0xb is DW_LANG_C99.
			// Not DW_LANG_Go, because lldb has no Go plugin and then shows no variables.
			Language:  0xb,
			File:      "<unknown>",
			Dir:       "",
			Producer:  "TinyGo",
			Optimized: c.Optimized,
		})
	}

	// Load comments such as //go:extern on globals.
	c.loadASTComments(pkg)

	if c.NeedsStackObjects {
		// Predeclare trackPointer, which is used everywhere we use runtime.alloc.
		c.getFunction(c.program.ImportedPackage("runtime").Members["trackPointer"].(*ssa.Function))
	}

	// Compile all functions, methods, and global variables in this package.
	irbuilder := c.mod.NewBuilder()
	defer irbuilder.Dispose()
	c.createPackage(irbuilder, ssaPkg)
	c.extendCallIntegers()

	// see: https://reviews.llvm.org/D18355
	if c.Debug {
		c.mod.AddNamedMetadataOperand("llvm.module.flags",
			c.ctx.MDNode([]llvm.Metadata{
				llvm.ConstInt(c.i32, 2, false).ConstantAsMetadata(), // Warning on mismatch
				c.ctx.MDString("Debug Info Version"),
				llvm.ConstInt(c.i32, 3, false).ConstantAsMetadata(), // DWARF version
			}),
		)
		c.mod.AddNamedMetadataOperand("llvm.module.flags",
			c.ctx.MDNode([]llvm.Metadata{
				llvm.ConstInt(c.i32, 7, false).ConstantAsMetadata(), // Max on mismatch
				c.ctx.MDString("Dwarf Version"),
				llvm.ConstInt(c.i32, 4, false).ConstantAsMetadata(),
			}),
		)
		if c.TinyGoVersion != "" {
			// It is necessary to set llvm.ident, otherwise debugging on MacOS
			// won't work.
			c.mod.AddNamedMetadataOperand("llvm.ident",
				c.ctx.MDNode(([]llvm.Metadata{
					c.ctx.MDString("TinyGo version " + c.TinyGoVersion),
				})))
		}
		c.dibuilder.Finalize()
		c.dibuilder.Destroy()
	}

	c.AddTargetABIFlag(c.mod)

	return c.mod, c.diagnostics
}

func (c *context) getRuntimeType(name string) types.Type {
	return c.runtimePkg.Scope().Lookup(name).(*types.TypeName).Type()
}

// getLLVMRuntimeType obtains a named type from the runtime package and returns
// it as a LLVM type, creating it if necessary. It is a shorthand for
// getLLVMType(getRuntimeType(name)).
func (c *context) getLLVMRuntimeType(name string) llvm.Type {
	return c.getLLVMType(c.getRuntimeType(name))
}

// getLLVMType returns a LLVM type for a Go type. It doesn't recreate already
// created types. This is somewhat important for performance, but especially
// important for named struct types (which should only be created once).
func (c *context) getLLVMType(goType types.Type) llvm.Type {
	// Try to load the LLVM type from the cache.
	// Note: *types.Named isn't unique when working with generics.
	// See https://github.com/golang/go/issues/53914
	// This is the reason for using typeutil.Map to lookup LLVM types for Go types.
	ival := c.llvmTypes.At(goType)
	if ival != nil {
		return ival.(llvm.Type)
	}
	// Not already created, so adding this type to the cache.
	llvmType := c.makeLLVMType(goType)
	c.llvmTypes.Set(goType, llvmType)
	return llvmType
}

// makeLLVMType creates a LLVM type for a Go type. Don't call this, use
// getLLVMType instead.
func (c *context) makeLLVMType(goType types.Type) llvm.Type {
	switch typ := types.Unalias(goType).(type) {
	case *types.Array:
		elemType := c.getLLVMType(typ.Elem())
		return llvm.ArrayType(elemType, int(typ.Len()))
	case *types.Basic:
		switch typ.Kind() {
		case types.Bool, types.UntypedBool:
			return c.i1
		case types.Int8, types.Uint8:
			return c.i8
		case types.Int16, types.Uint16:
			return c.i16
		case types.Int32, types.Uint32, types.UntypedRune:
			return c.i32
		case types.Int, types.Uint, types.UntypedInt:
			return c.intType
		case types.Int64, types.Uint64:
			return c.i64
		case types.Float32:
			return c.ctx.FloatType()
		case types.Float64, types.UntypedFloat:
			return c.ctx.DoubleType()
		case types.Complex64:
			return c.ctx.StructType([]llvm.Type{c.ctx.FloatType(), c.ctx.FloatType()}, false)
		case types.Complex128, types.UntypedComplex:
			return c.ctx.StructType([]llvm.Type{c.ctx.DoubleType(), c.ctx.DoubleType()}, false)
		case types.String, types.UntypedString:
			return c.getLLVMRuntimeType("_string")
		case types.Uintptr:
			return c.uintptrType
		case types.UnsafePointer:
			return c.dataPtrType
		default:
			panic("unknown basic type: " + typ.String())
		}
	case *types.Chan, *types.Map, *types.Pointer:
		return c.dataPtrType // all pointers are the same
	case *types.Interface:
		return c.getLLVMRuntimeType("_interface")
	case *types.Named:
		if st, ok := typ.Underlying().(*types.Struct); ok {
			// Structs are a special case. While other named types are ignored
			// in LLVM IR, named structs are implemented as named structs in
			// LLVM. This is because it is otherwise impossible to create
			// self-referencing types such as linked lists.
			llvmName := typ.String()
			llvmType := c.ctx.StructCreateNamed(llvmName)
			c.llvmTypes.Set(goType, llvmType) // avoid infinite recursion
			underlying := c.getLLVMType(st)
			llvmType.StructSetBody(underlying.StructElementTypes(), false)
			return llvmType
		}
		return c.getLLVMType(typ.Underlying())
	case *types.Signature: // function value
		return c.getFuncType(typ)
	case *types.Slice:
		members := []llvm.Type{
			c.dataPtrType,
			c.uintptrType, // len
			c.uintptrType, // cap
		}
		return c.ctx.StructType(members, false)
	case *types.Struct:
		members := make([]llvm.Type, typ.NumFields())
		for i := 0; i < typ.NumFields(); i++ {
			members[i] = c.getLLVMType(typ.Field(i).Type())
		}
		return c.ctx.StructType(members, false)
	case *types.TypeParam:
		return c.getLLVMType(typ.Underlying())
	case *types.Tuple:
		members := make([]llvm.Type, typ.Len())
		for i := 0; i < typ.Len(); i++ {
			members[i] = c.getLLVMType(typ.At(i).Type())
		}
		return c.ctx.StructType(members, false)
	default:
		panic("unknown type: " + goType.String())
	}
}

// Is this a pointer type of some sort? Can be unsafe.Pointer or any *T pointer.
func isPointer(typ types.Type) bool {
	if _, ok := typ.(*types.Pointer); ok {
		return true
	} else if typ, ok := typ.(*types.Basic); ok && typ.Kind() == types.UnsafePointer {
		return true
	} else {
		return false
	}
}

// Get the DWARF type for this Go type.
func (c *context) getDIType(typ types.Type) llvm.Metadata {
	if md, ok := c.ditypes[typ]; ok {
		return md
	}
	md := c.createDIType(typ)
	c.ditypes[typ] = md
	return md
}

// createDIType creates a new DWARF type. Don't call this function directly,
// call getDIType instead.
func (c *context) createDIType(typ types.Type) llvm.Metadata {
	llvmType := c.getLLVMType(typ)
	sizeInBytes := c.targetData.TypeAllocSize(llvmType)
	switch typ := typ.(type) {
	case *types.Alias:
		// Implement types.Alias just like types.Named: by treating them like a
		// C typedef.
		temporaryMDNode := c.dibuilder.CreateReplaceableCompositeType(llvm.Metadata{}, llvm.DIReplaceableCompositeType{
			Tag:         dwarf.TagTypedef,
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
		})
		c.ditypes[typ] = temporaryMDNode
		md := c.dibuilder.CreateTypedef(llvm.DITypedef{
			Type: c.getDIType(types.Unalias(typ)), // TODO: use typ.Rhs in Go 1.23
			Name: typ.String(),
		})
		temporaryMDNode.ReplaceAllUsesWith(md)
		return md
	case *types.Array:
		return c.dibuilder.CreateArrayType(llvm.DIArrayType{
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
			ElementType: c.getDIType(typ.Elem()),
			Subscripts: []llvm.DISubrange{
				{
					Lo:    0,
					Count: typ.Len(),
				},
			},
		})
	case *types.Basic:
		var encoding llvm.DwarfTypeEncoding
		if typ.Info()&types.IsBoolean != 0 {
			encoding = llvm.DW_ATE_boolean
		} else if typ.Info()&types.IsFloat != 0 {
			encoding = llvm.DW_ATE_float
		} else if typ.Info()&types.IsComplex != 0 {
			encoding = llvm.DW_ATE_complex_float
		} else if typ.Info()&types.IsUnsigned != 0 {
			encoding = llvm.DW_ATE_unsigned
		} else if typ.Info()&types.IsInteger != 0 {
			encoding = llvm.DW_ATE_signed
		} else if typ.Kind() == types.UnsafePointer {
			return c.dibuilder.CreatePointerType(llvm.DIPointerType{
				Name:         "unsafe.Pointer",
				SizeInBits:   c.targetData.TypeAllocSize(llvmType) * 8,
				AlignInBits:  uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
				AddressSpace: 0,
			})
		} else if typ.Info()&types.IsString != 0 {
			return c.dibuilder.CreateStructType(llvm.Metadata{}, llvm.DIStructType{
				Name:        "string",
				SizeInBits:  sizeInBytes * 8,
				AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
				Elements: []llvm.Metadata{
					c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
						Name:         "ptr",
						SizeInBits:   uint64(c.ptrBits),
						AlignInBits:  uint32(c.ptrAlign) * 8,
						OffsetInBits: 0,
						Type:         c.getDIType(types.NewPointer(types.Typ[types.Byte])),
					}),
					c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
						Name:         "len",
						SizeInBits:   uint64(c.ptrBits),
						AlignInBits:  uint32(c.ptrAlign) * 8,
						OffsetInBits: c.targetData.ElementOffset(llvmType, 1) * 8,
						Type:         c.getDIType(types.Typ[types.Uintptr]),
					}),
				},
			})
		} else {
			panic("unknown basic type")
		}
		return c.dibuilder.CreateBasicType(llvm.DIBasicType{
			Name:       typ.String(),
			SizeInBits: sizeInBytes * 8,
			Encoding:   encoding,
		})
	case *types.Chan:
		return c.getDIType(types.NewPointer(c.program.ImportedPackage("runtime").Members["channel"].(*ssa.Type).Type()))
	case *types.Interface:
		return c.getDIType(c.program.ImportedPackage("runtime").Members["_interface"].(*ssa.Type).Type())
	case *types.Map:
		// The typedef name gives debuggers the key and value types.
		return c.dibuilder.CreateTypedef(llvm.DITypedef{
			Type: c.getDIType(types.NewPointer(c.program.ImportedPackage("runtime").Members["hashmap"].(*ssa.Type).Type())),
			Name: typ.String(),
		})
	case *types.Named:
		// Placeholder metadata node, to be replaced afterwards.
		temporaryMDNode := c.dibuilder.CreateReplaceableCompositeType(llvm.Metadata{}, llvm.DIReplaceableCompositeType{
			Tag:         dwarf.TagTypedef,
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
		})
		c.ditypes[typ] = temporaryMDNode
		md := c.dibuilder.CreateTypedef(llvm.DITypedef{
			Type: c.getDIType(typ.Underlying()),
			Name: typ.String(),
		})
		temporaryMDNode.ReplaceAllUsesWith(md)
		return md
	case *types.Pointer:
		return c.dibuilder.CreatePointerType(llvm.DIPointerType{
			Pointee:      c.getDIType(typ.Elem()),
			SizeInBits:   c.targetData.TypeAllocSize(llvmType) * 8,
			AlignInBits:  uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
			AddressSpace: 0,
		})
	case *types.Signature:
		// actually a closure
		fields := llvmType.StructElementTypes()
		return c.dibuilder.CreateStructType(llvm.Metadata{}, llvm.DIStructType{
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
			Elements: []llvm.Metadata{
				c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
					Name:         "context",
					SizeInBits:   c.targetData.TypeAllocSize(fields[1]) * 8,
					AlignInBits:  uint32(c.targetData.ABITypeAlignment(fields[1])) * 8,
					OffsetInBits: 0,
					Type:         c.getDIType(types.Typ[types.UnsafePointer]),
				}),
				c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
					Name:         "fn",
					SizeInBits:   c.targetData.TypeAllocSize(fields[0]) * 8,
					AlignInBits:  uint32(c.targetData.ABITypeAlignment(fields[0])) * 8,
					OffsetInBits: c.targetData.ElementOffset(llvmType, 1) * 8,
					Type:         c.getDIType(types.Typ[types.UnsafePointer]),
				}),
			},
		})
	case *types.Slice:
		fields := llvmType.StructElementTypes()
		return c.dibuilder.CreateStructType(llvm.Metadata{}, llvm.DIStructType{
			Name:        typ.String(),
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
			Elements: []llvm.Metadata{
				c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
					Name:         "ptr",
					SizeInBits:   c.targetData.TypeAllocSize(fields[0]) * 8,
					AlignInBits:  uint32(c.targetData.ABITypeAlignment(fields[0])) * 8,
					OffsetInBits: 0,
					Type:         c.getDIType(types.NewPointer(typ.Elem())),
				}),
				c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
					Name:         "len",
					SizeInBits:   uint64(c.ptrBits),
					AlignInBits:  uint32(c.ptrAlign) * 8,
					OffsetInBits: c.targetData.ElementOffset(llvmType, 1) * 8,
					Type:         c.getDIType(types.Typ[types.Uintptr]),
				}),
				c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
					Name:         "cap",
					SizeInBits:   uint64(c.ptrBits),
					AlignInBits:  uint32(c.ptrAlign) * 8,
					OffsetInBits: c.targetData.ElementOffset(llvmType, 2) * 8,
					Type:         c.getDIType(types.Typ[types.Uintptr]),
				}),
			},
		})
	case *types.Struct:
		elements := make([]llvm.Metadata, typ.NumFields())
		for i := range elements {
			field := typ.Field(i)
			fieldType := field.Type()
			llvmField := c.getLLVMType(fieldType)
			elements[i] = c.dibuilder.CreateMemberType(llvm.Metadata{}, llvm.DIMemberType{
				Name:         field.Name(),
				SizeInBits:   c.targetData.TypeAllocSize(llvmField) * 8,
				AlignInBits:  uint32(c.targetData.ABITypeAlignment(llvmField)) * 8,
				OffsetInBits: c.targetData.ElementOffset(llvmType, i) * 8,
				Type:         c.getDIType(fieldType),
			})
		}
		md := c.dibuilder.CreateStructType(llvm.Metadata{}, llvm.DIStructType{
			SizeInBits:  sizeInBytes * 8,
			AlignInBits: uint32(c.targetData.ABITypeAlignment(llvmType)) * 8,
			Elements:    elements,
		})
		return md
	case *types.TypeParam:
		return c.getDIType(typ.Underlying())
	default:
		panic("unknown type while generating DWARF debug type: " + typ.String())
	}
}

// setDebugLocation sets the current debug location for the builder.
func (b *builder) setDebugLocation(pos token.Pos) {
	if pos == token.NoPos {
		// No debug information available for this instruction.
		b.SetCurrentDebugLocation(0, 0, b.difunc, llvm.Metadata{})
		return
	}

	position := b.program.Fset.Position(pos)
	if b.fn.Synthetic == "package initializer" {
		// Package initializers are treated specially, because while individual
		// Go SSA instructions have file/line/col information, the parent
		// function does not. LLVM doesn't store filename information per
		// instruction, only per function. We work around this difference by
		// creating a fake DIFunction for each Go file and say that the
		// instruction really came from that (fake) function but was inlined in
		// the package initializer function.
		position := b.program.Fset.Position(pos)
		name := filepath.Base(position.Filename)
		difunc, ok := b.initPseudoFuncs[name]
		if !ok {
			diFuncType := b.dibuilder.CreateSubroutineType(llvm.DISubroutineType{
				File: b.getDIFile(position.Filename),
			})
			difunc = b.dibuilder.CreateFunction(b.getDIFile(position.Filename), llvm.DIFunction{
				Name:         b.fn.RelString(nil) + "#" + name,
				File:         b.getDIFile(position.Filename),
				Line:         0,
				Type:         diFuncType,
				LocalToUnit:  true,
				IsDefinition: true,
				ScopeLine:    0,
				Flags:        llvm.FlagPrototyped,
				Optimized:    b.Optimized,
			})
			b.initPseudoFuncs[name] = difunc
		}
		b.SetCurrentDebugLocation(uint(position.Line), uint(position.Column), difunc, b.initInlinedAt)
		return
	}

	// Regular debug information.
	b.SetCurrentDebugLocation(uint(position.Line), uint(position.Column), b.difunc, llvm.Metadata{})
}

// getLocalVariable returns a debug info entry for a local variable, which may
// either be a parameter or a regular variable. It will create a new metadata
// entry if there isn't one for the variable yet. typ is the variable type as
// used in this function, with type parameters replaced.
func (b *builder) getLocalVariable(variable *types.Var, typ types.Type) llvm.Metadata {
	if dilocal, ok := b.dilocals[variable]; ok {
		// DILocalVariable was already created, return it directly.
		return dilocal
	}

	pos := b.program.Fset.Position(variable.Pos())

	// Check whether this is a function parameter.
	for i, param := range b.fn.Params {
		if param.Object().(*types.Var) == variable {
			// Yes it is, create it as a function parameter.
			dilocal := b.dibuilder.CreateParameterVariable(b.difunc, llvm.DIParameterVariable{
				Name:           param.Name(),
				File:           b.getDIFile(pos.Filename),
				Line:           pos.Line,
				Type:           b.getDIType(typ),
				AlwaysPreserve: true,
				ArgNo:          i + 1,
			})
			b.dilocals[variable] = dilocal
			return dilocal
		}
	}

	// No, it's not a parameter. Create a regular (auto) variable.
	dilocal := b.dibuilder.CreateAutoVariable(b.difunc, llvm.DIAutoVariable{
		Name:           variable.Name(),
		File:           b.getDIFile(pos.Filename),
		Line:           pos.Line,
		Type:           b.getDIType(typ),
		AlwaysPreserve: true,
	})
	b.dilocals[variable] = dilocal
	return dilocal
}

// substTypeArgs replaces type parameters in a variable type with the type
// arguments of this instance. Unhandled types are returned unchanged.
func (b *builder) substTypeArgs(t types.Type) types.Type {
	fn := b.fn
	for fn != nil && fn.Origin() == nil {
		fn = fn.Parent()
	}
	if fn == nil {
		return t
	}
	params := fn.Origin().TypeParams()
	args := fn.TypeArgs()
	if params.Len() != len(args) {
		return t
	}
	var subst func(t types.Type) types.Type
	substTuple := func(t *types.Tuple) *types.Tuple {
		if t == nil {
			return nil
		}
		vars := make([]*types.Var, t.Len())
		for i := range vars {
			v := t.At(i)
			vars[i] = types.NewParam(v.Pos(), v.Pkg(), v.Name(), subst(v.Type()))
		}
		return types.NewTuple(vars...)
	}
	substSignature := func(t *types.Signature) *types.Signature {
		return types.NewSignatureType(nil, nil, nil, substTuple(t.Params()), substTuple(t.Results()), t.Variadic())
	}
	subst = func(t types.Type) types.Type {
		switch t := t.(type) {
		case *types.Alias:
			return subst(types.Unalias(t))
		case *types.Struct:
			fields := make([]*types.Var, t.NumFields())
			tags := make([]string, t.NumFields())
			for i := range fields {
				f := t.Field(i)
				fields[i] = types.NewField(f.Pos(), f.Pkg(), f.Name(), subst(f.Type()), f.Embedded())
				tags[i] = t.Tag(i)
			}
			return types.NewStruct(fields, tags)
		case *types.Signature:
			return substSignature(t)
		case *types.Interface:
			methods := make([]*types.Func, t.NumExplicitMethods())
			for i := range methods {
				m := t.ExplicitMethod(i)
				methods[i] = types.NewFunc(m.Pos(), m.Pkg(), m.Name(), substSignature(m.Type().(*types.Signature)))
			}
			embeddeds := make([]types.Type, t.NumEmbeddeds())
			for i := range embeddeds {
				embeddeds[i] = subst(t.EmbeddedType(i))
			}
			return types.NewInterfaceType(methods, embeddeds).Complete()
		case *types.TypeParam:
			for i := range params.Len() {
				if params.At(i) == t {
					return args[i]
				}
			}
		case *types.Pointer:
			return types.NewPointer(subst(t.Elem()))
		case *types.Slice:
			return types.NewSlice(subst(t.Elem()))
		case *types.Array:
			return types.NewArray(subst(t.Elem()), t.Len())
		case *types.Map:
			return types.NewMap(subst(t.Key()), subst(t.Elem()))
		case *types.Chan:
			return types.NewChan(t.Dir(), subst(t.Elem()))
		case *types.Named:
			if t.TypeArgs().Len() == 0 {
				return t
			}
			targs := make([]types.Type, t.TypeArgs().Len())
			for i := range targs {
				targs[i] = subst(t.TypeArgs().At(i))
			}
			if inst, err := types.Instantiate(nil, t.Origin(), targs, false); err == nil {
				return inst
			}
		}
		return t
	}
	return subst(t)
}

// createDebugRef emits debug info for a local variable at an ssa.DebugRef.
func (b *builder) createDebugRef(instr *ssa.DebugRef) {
	variable, ok := instr.Object().(*types.Var)
	if !ok || variable.IsField() {
		return
	}
	if variable.Pkg() != nil && variable.Parent() == variable.Pkg().Scope() {
		// Package-level variable, described by its global.
		return
	}
	if b.memoryVars[variable] {
		// Described by its memory, see createAllocDebugValue.
		return
	}
	if instr.IsAddr {
		b.createAddrDebugRef(instr, variable)
		return
	}
	x := instr.X
	varType := b.substTypeArgs(variable.Type())
	if !types.Identical(x.Type(), varType) {
		// The value may be the variable after an implicit conversion.
		mi, ok := x.(*ssa.MakeInterface)
		if !ok || !types.Identical(mi.X.Type(), varType) {
			return
		}
		x = mi.X
	}
	dbgVar := b.getLocalVariable(variable, x.Type())
	loc := b.debugRefLoc(instr)
	ptr, indirect := b.indirectValues[x]
	if unop, ok := x.(*ssa.UnOp); indirect && ok && b.canUseDereferencePointer(unop) {
		// ptr is the source of the dereference, which can change later.
		indirect = false
	}
	if indirect {
		expr := b.dibuilder.CreateExpression([]uint64{0x06}) // DW_OP_deref, DWARF 5 section 2.5.1.3.
		b.dibuilder.InsertValueAtEnd(ptr, dbgVar, expr, loc, b.GetInsertBlock())
		return
	}
	value := b.getValue(x, getPos(instr))
	if !b.Optimized {
		b.storeDebugSlot(variable, value, dbgVar, loc)
		return
	}
	b.insertDebugValue(value, dbgVar, loc, b.GetInsertBlock())
}

// storeDebugSlot copies a local to a stack slot that describes it. Codegen at
// -O0 does not track values once their register is reused. clang -O0 also
// keeps locals in memory.
func (b *builder) storeDebugSlot(variable *types.Var, value llvm.Value, dbgVar llvm.Metadata, loc llvm.DebugLoc) {
	slot, ok := b.debugSlots[variable]
	if !ok || slot.AllocatedType() != value.Type() {
		slot = llvmutil.CreateEntryBlockAlloca(b.Builder, value.Type(), variable.Name()+".debug")
		b.debugSlots[variable] = slot
	}
	b.CreateStore(value, slot)
	expr := b.dibuilder.CreateExpression([]uint64{0x06}) // DW_OP_deref, DWARF 5 section 2.5.1.3.
	b.dibuilder.InsertValueAtEnd(slot, dbgVar, expr, loc, b.GetInsertBlock())
}

// findAllocVars finds the locals that go/ssa keeps in memory. Their Alloc has
// the name and position of the variable, see emitLocalVar in go/ssa.
func (b *builder) findAllocVars() {
	type varKey struct {
		name string
		pos  token.Pos
	}
	allocs := make(map[varKey]*ssa.Alloc)
	for _, block := range b.fn.Blocks {
		for _, instr := range block.Instrs {
			if alloc, ok := instr.(*ssa.Alloc); ok && alloc.Comment != "" {
				allocs[varKey{alloc.Comment, alloc.Pos()}] = alloc
			}
		}
	}
	b.allocVars = make(map[*ssa.Alloc]*types.Var)
	b.memoryVars = make(map[*types.Var]bool)
	add := func(variable *types.Var) {
		alloc := allocs[varKey{variable.Name(), variable.Pos()}]
		if alloc == nil {
			return
		}
		elem := alloc.Type().Underlying().(*types.Pointer).Elem()
		if types.Identical(elem, b.substTypeArgs(variable.Type())) {
			b.allocVars[alloc] = variable
			b.memoryVars[variable] = true
		}
	}
	// Captured parameters are spilled to an Alloc, see addSpilledParam in go/ssa.
	for _, param := range b.fn.Params {
		if variable, ok := param.Object().(*types.Var); ok {
			add(variable)
		}
	}
	for _, block := range b.fn.Blocks {
		for _, instr := range block.Instrs {
			if ref, ok := instr.(*ssa.DebugRef); ok {
				if variable, ok := ref.Object().(*types.Var); ok && !variable.IsField() {
					add(variable)
				}
			}
		}
	}
}

// createAllocDebugValue describes a local by the memory that holds it. The
// memory stays valid for the whole scope, unlike values loaded from it.
func (b *builder) createAllocDebugValue(alloc *ssa.Alloc, ptr llvm.Value) {
	variable := b.allocVars[alloc]
	if variable == nil {
		return
	}
	elem := alloc.Type().Underlying().(*types.Pointer).Elem()
	pos := b.program.Fset.Position(alloc.Pos())
	loc := llvm.DebugLoc{Line: uint(pos.Line), Col: uint(pos.Column), Scope: b.difunc}
	expr := b.dibuilder.CreateExpression([]uint64{0x06}) // DW_OP_deref, DWARF 5 section 2.5.1.3.
	b.dibuilder.InsertValueAtEnd(ptr, b.getLocalVariable(variable, elem), expr, loc, b.GetInsertBlock())
}

func (b *builder) debugRefLoc(instr *ssa.DebugRef) llvm.DebugLoc {
	pos := b.program.Fset.Position(instr.Pos())
	return llvm.DebugLoc{
		Line:  uint(pos.Line),
		Col:   uint(pos.Column),
		Scope: b.difunc,
	}
}

// createAddrDebugRef describes a variable through the memory that holds it,
// which stays valid while the variable lives in an alloca or on the heap.
func (b *builder) createAddrDebugRef(instr *ssa.DebugRef, variable *types.Var) {
	switch instr.X.(type) {
	case *ssa.Alloc, *ssa.FreeVar:
	default:
		return
	}
	ptrType, ok := instr.X.Type().Underlying().(*types.Pointer)
	if !ok || !types.Identical(ptrType.Elem(), b.substTypeArgs(variable.Type())) {
		return
	}
	value := b.getValue(instr.X, getPos(instr))
	expr := b.dibuilder.CreateExpression([]uint64{0x06}) // DW_OP_deref, DWARF 5 section 2.5.1.3.
	b.dibuilder.InsertValueAtEnd(value, b.getLocalVariable(variable, ptrType.Elem()), expr, b.debugRefLoc(instr), b.GetInsertBlock())
}

// maxDebugFields limits how many pieces describe one aggregate value.
const maxDebugFields = 64

type debugField struct {
	value  llvm.Value
	offset uint64
}

// insertDebugValue describes a value one field at a time, because codegen only
// records the first register of a whole aggregate.
func (b *builder) insertDebugValue(value llvm.Value, dbgVar llvm.Metadata, loc llvm.DebugLoc, block llvm.BasicBlock) {
	size := b.targetData.TypeAllocSize(value.Type())
	b.insertDebugValuePiece(value, 0, size, dbgVar, loc, block)
}

// insertDebugValuePiece describes value, stored at offset in a variable of
// varSize bytes.
func (b *builder) insertDebugValuePiece(value llvm.Value, offset, varSize uint64, dbgVar llvm.Metadata, loc llvm.DebugLoc, block llvm.BasicBlock) {
	var fields []debugField
	if !b.debugAggregateFields(value, offset, &fields) || len(fields) > maxDebugFields {
		// Field values would need extractvalue instructions that only debug
		// info uses, and those get removed. A single scalar fits one register,
		// so codegen describes it correctly. Otherwise mark it unavailable.
		fields = []debugField{{value, offset}}
		if count, exceeded := aggregateValueCountLimit(value.Type(), 0, 1); exceeded || count != 1 {
			fields[0].value = llvm.Undef(value.Type())
		}
	}
	for _, field := range fields {
		fieldSize := b.targetData.TypeAllocSize(field.value.Type())
		expr := b.dibuilder.CreateExpression(nil)
		if fieldSize != varSize {
			expr = b.dibuilder.CreateExpression([]uint64{
				0x1000, // DW_OP_LLVM_fragment
				field.offset * 8,
				fieldSize * 8,
			})
		}
		b.dibuilder.InsertValueAtEnd(field.value, dbgVar, expr, loc, block)
	}
}

// debugAggregateFields is like flattenAggregate but only uses constants and
// insertvalue operands. It reports false if any field is not available.
func (b *builder) debugAggregateFields(v llvm.Value, offset uint64, fields *[]debugField) bool {
	t := v.Type()
	var n int
	switch t.TypeKind() {
	case llvm.StructTypeKind:
		n = t.StructElementTypesCount()
	case llvm.ArrayTypeKind:
		n = t.ArrayLength()
	default:
		*fields = append(*fields, debugField{v, offset})
		return true
	}
	for i := range n {
		var fieldType llvm.Type
		var fieldOffset uint64
		if t.TypeKind() == llvm.StructTypeKind {
			fieldType = t.StructElementTypes()[i]
			fieldOffset = b.targetData.ElementOffset(t, i)
		} else {
			fieldType = t.ElementType()
			fieldOffset = uint64(i) * b.targetData.TypeAllocSize(fieldType)
		}
		if b.targetData.TypeAllocSize(fieldType) == 0 {
			continue
		}
		if len(*fields) > maxDebugFields {
			return false
		}
		fieldValue, ok := b.debugExtractValue(v, i)
		if !ok || !b.debugAggregateFields(fieldValue, offset+fieldOffset, fields) {
			return false
		}
	}
	return true
}

func (b *builder) debugExtractValue(v llvm.Value, index int) (llvm.Value, bool) {
	agg := v
	for ; !agg.IsAInsertValueInst().IsNil(); agg = agg.Operand(0) {
		if indices := agg.Indices(); len(indices) == 1 && int(indices[0]) == index {
			return agg.Operand(1), true
		}
	}
	if agg.IsConstant() {
		// The IR builder folds this to a constant.
		return b.CreateExtractValue(agg, index, ""), true
	}
	return llvm.Value{}, false
}

// attachDebugInfo adds debug info to a function. It returns the
// DISubprogram metadata node.
func (c *context) attachDebugInfo(f *ssa.Function) llvm.Metadata {
	pos := c.program.Fset.Position(f.Syntax().Pos())
	_, fn := c.getFunction(f)
	return c.attachDebugInfoRaw(f, fn, "", pos.Filename, pos.Line)
}

// attachDebugInfoRaw adds debug info to a function. It returns the
// DISubprogram metadata node. This method allows some more control over how
// debug info is added to the function.
func (c *context) attachDebugInfoRaw(f *ssa.Function, llvmFn llvm.Value, suffix, filename string, line int) llvm.Metadata {
	return c.attachDebugInfoRawWithDefinition(f, llvmFn, suffix, filename, line, true)
}

func (c *context) attachDebugInfoDeclarationRaw(f *ssa.Function, llvmFn llvm.Value, suffix, filename string, line int) llvm.Metadata {
	return c.attachDebugInfoRawWithDefinition(f, llvmFn, suffix, filename, line, false)
}

func (c *context) attachDebugInfoRawWithDefinition(f *ssa.Function, llvmFn llvm.Value, suffix, filename string, line int, isDefinition bool) llvm.Metadata {
	// Debug info for this function.
	// The first element is the return type, see DISubroutineType in llvm/IR/DebugInfoMetadata.h.
	diparams := make([]llvm.Metadata, 0, f.Signature.Params().Len()+2)
	diparams = append(diparams, c.getDIResultType(f.Signature.Results()))
	for _, param := range getParams(f.Signature) {
		diparams = append(diparams, c.getDIType(param.Type()))
	}
	diFuncType := c.dibuilder.CreateSubroutineType(llvm.DISubroutineType{
		File:       c.getDIFile(filename),
		Parameters: diparams,
		Flags:      0, // ?
	})
	difunc := c.dibuilder.CreateFunction(c.getDIFile(filename), llvm.DIFunction{
		Name:         f.RelString(nil) + suffix,
		LinkageName:  c.getFunctionInfo(f).linkName + suffix,
		File:         c.getDIFile(filename),
		Line:         line,
		Type:         diFuncType,
		LocalToUnit:  true,
		IsDefinition: isDefinition,
		ScopeLine:    0,
		Flags:        llvm.FlagPrototyped,
		Optimized:    c.Optimized,
	})
	llvmFn.SetSubprogram(difunc)
	return difunc
}

// getDIResultType returns the debug type of a function result. Multiple
// results are returned as a struct, like in the LLVM function type.
func (c *context) getDIResultType(results *types.Tuple) llvm.Metadata {
	switch results.Len() {
	case 0:
		return llvm.Metadata{}
	case 1:
		return c.getDIType(results.At(0).Type())
	}
	fields := make([]*types.Var, results.Len())
	for i := range fields {
		fields[i] = types.NewField(token.NoPos, nil, "r"+strconv.Itoa(i), results.At(i).Type(), false)
	}
	return c.getDIType(types.NewStruct(fields, nil))
}

// getDIFile returns a DIFile metadata node for the given filename. It tries to
// use one that was already created, otherwise it falls back to creating a new
// one.
func (c *context) getDIFile(filename string) llvm.Metadata {
	if _, ok := c.difiles[filename]; !ok {
		recordedPath := c.loaderPkg.RecordedPath(filename)
		dir, file := filepath.Split(recordedPath)
		if dir != "" {
			dir = dir[:len(dir)-1]
		}
		c.difiles[filename] = c.dibuilder.CreateFile(file, dir)
	}
	return c.difiles[filename]
}

// createPackage builds the LLVM IR for all types, methods, and global variables
// in the given package.
func (c *context) createPackage(irbuilder llvm.Builder, pkg *ssa.Package) {
	// Sort by position, so that the order of the functions in the IR matches
	// the order of functions in the source file. This is useful for testing,
	// for example.
	var members []string
	for name := range pkg.Members {
		members = append(members, name)
	}
	sort.Slice(members, func(i, j int) bool {
		iPos := pkg.Members[members[i]].Pos()
		jPos := pkg.Members[members[j]].Pos()
		if iPos == jPos {
			// Cannot sort by pos, so do it by name.
			return members[i] < members[j]
		}
		return iPos < jPos
	})

	// Define all functions.
	for _, name := range members {
		member := pkg.Members[name]
		switch member := member.(type) {
		case *ssa.Function:
			if member.TypeParams() != nil {
				// Do not try to build generic (non-instantiated) functions.
				continue
			}
			// Create the function definition.
			b := newBuilder(c, irbuilder, member)
			if ok := b.defineMathOp(); ok {
				// The body of this function (if there is one) is ignored and
				// replaced with a LLVM intrinsic call.
				continue
			}
			if ok := b.defineMathBitsIntrinsic(); ok {
				// Like a math intrinsic, the body of this function was replaced
				// with a LLVM intrinsic.
				continue
			}
			if ok := b.defineCryptoIntrinsic(); ok {
				// Body of this function was replaced
				continue
			}
			if member.Blocks == nil {
				// Try to define this as an intrinsic function.
				b.defineIntrinsicFunction()
				// It might not be an intrinsic function but simply an external
				// function (defined via //go:linkname). Leave it undefined in
				// that case.
				continue
			}
			if isInitFunc(member) {
				b.llvmFn.SetLinkage(llvm.InternalLinkage)
			}
			b.createFunction()
		case *ssa.Type:
			if types.IsInterface(member.Type()) {
				// Interfaces don't have concrete methods.
				continue
			}
			if _, isalias := member.Type().(*types.Alias); isalias {
				// Aliases don't need to be redefined, since they just refer to
				// an already existing type whose methods will be defined.
				continue
			}

			// Named type. We should make sure all methods are created.
			// This includes both functions with pointer receivers and those
			// without.
			for _, typ := range []types.Type{member.Type(), types.NewPointer(member.Type())} {
				for method := range pkg.Prog.MethodSets.MethodSet(typ).Methods() {
					if isGenericMethod(method.Obj().(*types.Func)) {
						// Built per instantiation, like a generic function.
						continue
					}
					// Parse this method.
					fn := pkg.Prog.MethodValue(method)
					if fn == nil {
						continue // probably a generic method
					}
					if member.Type().String() != member.String() {
						// This is a member on a type alias. Do not build such a
						// function.
						continue
					}
					if fn.Blocks == nil {
						// Try to define this as an intrinsic method, or leave it
						// as an external function.
						newBuilder(c, irbuilder, fn).defineIntrinsicFunction()
						continue
					}
					if fn.Synthetic != "" && fn.Synthetic != "package initializer" {
						// This function is a kind of wrapper function (created by
						// the ssa package, not appearing in the source code) that
						// is created by the getFunction method as needed.
						// Therefore, don't build it here to avoid "function
						// redeclared" errors.
						continue
					}
					// Create the function definition.
					b := newBuilder(c, irbuilder, fn)
					b.createFunction()
				}
			}
		case *ssa.Global:
			// Global variable.
			info := c.getGlobalInfo(member)
			global := c.getGlobal(member)
			if files, ok := c.embedGlobals[member.Name()]; ok {
				c.createEmbedGlobal(member, global, files)
			} else if !info.extern {
				global.SetInitializer(llvm.ConstNull(global.GlobalValueType()))
				global.SetVisibility(llvm.HiddenVisibility)
				if info.section != "" {
					if (info.section == ".psram" || strings.HasPrefix(info.section, ".psram.")) && typeHasPointers(global.GlobalValueType()) {
						c.addError(member.Pos(), "//go:section .psram cannot be used on variables containing pointers")
					}
					global.SetSection(info.section)
				}
			}
		}
	}

	// Add forwarding functions for functions that would otherwise be
	// implemented in assembly.
	for _, name := range members {
		member := pkg.Members[name]
		switch member := member.(type) {
		case *ssa.Function:
			if member.Blocks != nil {
				continue // external function
			}
			info := c.getFunctionInfo(member)
			if aliasName, ok := stdlibAliases[info.linkName]; ok {
				alias := c.mod.NamedFunction(aliasName)
				if alias.IsNil() {
					// Shouldn't happen, but perhaps best to just ignore.
					// The error will be a link error, if there is an error.
					continue
				}
				b := newBuilder(c, irbuilder, member)
				b.createAlias(alias)
			}
		}
	}
}

// createEmbedGlobal creates an initializer for a //go:embed global variable.
func (c *context) createEmbedGlobal(member *ssa.Global, global llvm.Value, files []*loader.EmbedFile) {
	switch typ := member.Type().(*types.Pointer).Elem().Underlying().(type) {
	case *types.Basic:
		// String type.
		if typ.Kind() != types.String {
			// This is checked at the AST level, so should be unreachable.
			panic("expected a string type")
		}
		if len(files) != 1 {
			c.addError(member.Pos(), fmt.Sprintf("//go:embed for a string should be given exactly one file, got %d", len(files)))
			return
		}
		strObj := c.getEmbedFileString(files[0])
		global.SetInitializer(strObj)
		global.SetVisibility(llvm.HiddenVisibility)

	case *types.Slice:
		if typ.Elem().Underlying().(*types.Basic).Kind() != types.Byte {
			// This is checked at the AST level, so should be unreachable.
			panic("expected a byte slice")
		}
		if len(files) != 1 {
			c.addError(member.Pos(), fmt.Sprintf("//go:embed for a string should be given exactly one file, got %d", len(files)))
			return
		}
		file := files[0]
		bufferValue := c.ctx.ConstString(string(file.Data), false)
		slicePtr := llvm.AddGlobal(c.mod, bufferValue.Type(), c.pkg.Path()+"$embedslice")
		slicePtr.SetInitializer(bufferValue)
		slicePtr.SetLinkage(llvm.InternalLinkage)
		slicePtr.SetAlignment(1)
		sliceLen := llvm.ConstInt(c.uintptrType, file.Size, false)
		sliceObj := c.ctx.ConstStruct([]llvm.Value{slicePtr, sliceLen, sliceLen}, false)
		global.SetInitializer(sliceObj)
		global.SetVisibility(llvm.HiddenVisibility)

		if c.Debug {
			// Add debug info to the slice backing array.
			position := c.program.Fset.Position(member.Pos())
			diglobal := c.dibuilder.CreateGlobalVariableExpression(llvm.Metadata{}, llvm.DIGlobalVariableExpression{
				File:        c.getDIFile(position.Filename),
				Line:        position.Line,
				Type:        c.getDIType(types.NewArray(types.Typ[types.Byte], int64(len(file.Data)))),
				LocalToUnit: true,
				Expr:        c.dibuilder.CreateExpression(nil),
			})
			slicePtr.AddMetadata(0, diglobal)
		}

	case *types.Struct:
		// Assume this is an embed.FS struct:
		// https://cs.opensource.google/go/go/+/refs/tags/go1.18.2:src/embed/embed.go;l=148
		// It looks like this:
		//   type FS struct {
		//       files *file
		//   }

		// Make a slice of the files, as they will appear in the binary. They
		// are sorted in a special way to allow for binary searches, see
		// src/embed/embed.go for details.
		dirset := map[string]struct{}{}
		var allFiles []*loader.EmbedFile
		for _, file := range files {
			allFiles = append(allFiles, file)
			dirname := file.Name
			for {
				dirname, _ = path.Split(path.Clean(dirname))
				if dirname == "" {
					break
				}
				if _, ok := dirset[dirname]; ok {
					break
				}
				dirset[dirname] = struct{}{}
				allFiles = append(allFiles, &loader.EmbedFile{
					Name: dirname,
				})
			}
		}
		sort.Slice(allFiles, func(i, j int) bool {
			dir1, name1 := path.Split(path.Clean(allFiles[i].Name))
			dir2, name2 := path.Split(path.Clean(allFiles[j].Name))
			if dir1 != dir2 {
				return dir1 < dir2
			}
			return name1 < name2
		})

		// Make the backing array for the []files slice. This is a LLVM global.
		embedFileStructType := typ.Field(0).Type().(*types.Pointer).Elem().(*types.Slice).Elem()
		llvmEmbedFileStructType := c.getLLVMType(embedFileStructType)
		llvmEmbedFileFieldTypes := llvmEmbedFileStructType.StructElementTypes()
		llvmEmbedFileFieldZeros := make([]llvm.Value, len(llvmEmbedFileFieldTypes))
		for i, t := range llvmEmbedFileFieldTypes {
			llvmEmbedFileFieldZeros[i] = llvm.ConstNull(t)
		}
		llvmEmbedFieldScratch := make([]llvm.Value, len(llvmEmbedFileFieldZeros))
		fileStructs := make([]llvm.Value, len(allFiles))
		for i, file := range allFiles {
			// TODO: actually include the file hash instead of doing this
			copy(llvmEmbedFieldScratch, llvmEmbedFileFieldZeros)
			llvmEmbedFieldScratch[0] = c.createConst(ssa.NewConst(constant.MakeString(file.Name), types.Typ[types.String]), getPos(member))
			if file.Hash != "" {
				llvmEmbedFieldScratch[1] = c.getEmbedFileString(file) // "data" field
			}
			fileStructs[i] = llvm.ConstNamedStruct(llvmEmbedFileStructType, llvmEmbedFieldScratch)
		}
		sliceDataInitializer := llvm.ConstArray(llvmEmbedFileStructType, fileStructs)
		sliceDataGlobal := llvm.AddGlobal(c.mod, sliceDataInitializer.Type(), c.pkg.Path()+"$embedfsfiles")
		sliceDataGlobal.SetInitializer(sliceDataInitializer)
		sliceDataGlobal.SetLinkage(llvm.InternalLinkage)
		sliceDataGlobal.SetGlobalConstant(true)
		sliceDataGlobal.SetUnnamedAddr(true)
		sliceDataGlobal.SetAlignment(c.targetData.ABITypeAlignment(sliceDataInitializer.Type()))
		if c.Debug {
			// Add debug information for code size attribution (among others).
			position := c.program.Fset.Position(member.Pos())
			diglobal := c.dibuilder.CreateGlobalVariableExpression(llvm.Metadata{}, llvm.DIGlobalVariableExpression{
				File:        c.getDIFile(position.Filename),
				Line:        position.Line,
				Type:        c.getDIType(types.NewArray(embedFileStructType, int64(len(allFiles)))),
				LocalToUnit: true,
				Expr:        c.dibuilder.CreateExpression(nil),
			})
			sliceDataGlobal.AddMetadata(0, diglobal)
		}

		// Create the slice object itself.
		// Because embed.FS refers to it as *[]embed.file instead of a plain
		// []embed.file, we have to store this as a global.
		sliceLen := llvm.ConstInt(c.uintptrType, uint64(len(fileStructs)), false)
		sliceInitializer := c.ctx.ConstStruct([]llvm.Value{sliceDataGlobal, sliceLen, sliceLen}, false)
		sliceGlobal := llvm.AddGlobal(c.mod, sliceInitializer.Type(), c.pkg.Path()+"$embedfsslice")
		sliceGlobal.SetInitializer(sliceInitializer)
		sliceGlobal.SetLinkage(llvm.InternalLinkage)
		sliceGlobal.SetGlobalConstant(true)
		sliceGlobal.SetUnnamedAddr(true)
		sliceGlobal.SetAlignment(c.targetData.ABITypeAlignment(sliceInitializer.Type()))
		if c.Debug {
			position := c.program.Fset.Position(member.Pos())
			diglobal := c.dibuilder.CreateGlobalVariableExpression(llvm.Metadata{}, llvm.DIGlobalVariableExpression{
				File:        c.getDIFile(position.Filename),
				Line:        position.Line,
				Type:        c.getDIType(types.NewSlice(embedFileStructType)),
				LocalToUnit: true,
				Expr:        c.dibuilder.CreateExpression(nil),
			})
			sliceGlobal.AddMetadata(0, diglobal)
		}

		// Define the embed.FS struct. It has only one field: the files (as a
		// *[]embed.file).
		embedFSType := c.getLLVMType(member.Type().(*types.Pointer).Elem())
		initializer := llvm.ConstNamedStruct(embedFSType, []llvm.Value{sliceGlobal})
		global.SetInitializer(initializer)
		global.SetVisibility(llvm.HiddenVisibility)
		global.SetAlignment(c.targetData.ABITypeAlignment(embedFSType))
	}
}

// getEmbedFileString returns the (constant) string object with the contents of
// the given file. This is a llvm.Value of a regular Go string.
func (c *context) getEmbedFileString(file *loader.EmbedFile) llvm.Value {
	dataGlobalName := "embed/file_" + file.Hash
	dataGlobal := c.mod.NamedGlobal(dataGlobalName)
	dataGlobalType := llvm.ArrayType(c.i8, int(file.Size))
	if dataGlobal.IsNil() {
		dataGlobal = llvm.AddGlobal(c.mod, dataGlobalType, dataGlobalName)
	}
	strLen := llvm.ConstInt(c.uintptrType, file.Size, false)
	return llvm.ConstNamedStruct(c.getLLVMRuntimeType("_string"), []llvm.Value{dataGlobal, strLen})
}

// Start defining a function so that it can be filled with instructions: load
// parameters, create basic blocks, and set up debug information.
// This is separated out from createFunction() so that it is also usable to
// define compiler intrinsics like the atomic operations in sync/atomic.
func (b *builder) createFunctionStart(intrinsic bool) {
	if b.dumpSSA {
		fmt.Printf("\nfunc %s:\n", b.fn)
	}
	if !b.llvmFn.IsDeclaration() {
		errValue := b.llvmFn.Name() + " redeclared in this program"
		fnPos := getPosition(b.llvmFn)
		if fnPos.IsValid() {
			errValue += "\n\tprevious declaration at " + fnPos.String()
		}
		b.addError(b.fn.Pos(), errValue)
		return
	}

	b.addStandardDefinedAttributes(b.llvmFn)
	if b.info.isNoRuntime() {
		b.llvmFn.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-noruntime", ""))
	}
	if !b.info.isExported() {
		// Do not set visibility for local linkage (internal or private).
		// Otherwise a "local linkage requires default visibility"
		// assertion error in llvm-project/llvm/include/llvm/IR/GlobalValue.h:236
		// is thrown.
		if b.llvmFn.Linkage() != llvm.InternalLinkage &&
			b.llvmFn.Linkage() != llvm.PrivateLinkage {
			b.llvmFn.SetVisibility(llvm.HiddenVisibility)
		}
		b.llvmFn.SetUnnamedAddr(true)
	}
	if b.info.section != "" {
		b.llvmFn.SetSection(b.info.section)
	}
	if b.info.isExported() && strings.HasPrefix(b.Triple, "wasm") {
		// Set the exported name. This is necessary for WebAssembly because
		// otherwise the function is not exported.
		functionAttr := b.ctx.CreateStringAttribute("wasm-export-name", b.info.linkName)
		b.llvmFn.AddFunctionAttr(functionAttr)
		// Unlike most targets, exported functions are actually visible in
		// WebAssembly (even if it's not called from within the WebAssembly
		// module). But LTO generally optimizes such functions away. Therefore,
		// exported functions must be explicitly marked as used.
		llvmutil.AppendToGlobal(b.mod, "llvm.used", b.llvmFn)
	}

	// Some functions have a pragma controlling the inlining level.
	switch b.info.inline() {
	case inlineHint:
		// Add LLVM inline hint to functions with //go:inline pragma.
		inline := b.ctx.CreateEnumAttribute(llvm.AttributeKindID("inlinehint"), 0)
		b.llvmFn.AddFunctionAttr(inline)
	case inlineNone:
		// Add LLVM attribute to always avoid inlining this function.
		noinline := b.ctx.CreateEnumAttribute(llvm.AttributeKindID("noinline"), 0)
		b.llvmFn.AddFunctionAttr(noinline)
	}

	if b.info.isInterrupt() {
		// Mark this function as an interrupt.
		// This is necessary on MCUs that don't push caller saved registers when
		// entering an interrupt, such as on AVR.
		if strings.HasPrefix(b.Triple, "avr") {
			b.llvmFn.AddFunctionAttr(b.ctx.CreateStringAttribute("signal", ""))
		} else {
			b.addError(b.fn.Pos(), "//go:interrupt not supported on this architecture")
		}
	}

	// Add debug info, if needed.
	if b.Debug {
		if b.fn.Synthetic == "package initializer" {
			// Package initializer functions have no debug info. Create some
			// fake debug info to at least have *something*.
			b.difunc = b.attachDebugInfoRaw(b.fn, b.llvmFn, "", b.packageDir, 0)
		} else if b.fn.Syntax() != nil {
			// Create debug info file if needed.
			b.difunc = b.attachDebugInfo(b.fn)
		} else if b.fn.Pos().IsValid() {
			// Synthetic wrappers such as $bound and $thunk have no syntax but share the
			// position of the wrapped method. See https://pkg.go.dev/golang.org/x/tools/go/ssa#Function
			pos := b.program.Fset.Position(b.fn.Pos())
			b.difunc = b.attachDebugInfoRaw(b.fn, b.llvmFn, "", pos.Filename, pos.Line)
		}
	}

	// Pre-create all basic blocks in the function.
	var entryBlock llvm.BasicBlock
	if intrinsic {
		// This function isn't defined in Go SSA. It is probably a compiler
		// intrinsic (like an atomic operation). Create the entry block
		// manually.
		entryBlock = b.ctx.AddBasicBlock(b.llvmFn, "entry")
		// Intrinsics may create internal branches (e.g. nil checks).
		// They will attempt to access b.currentBlockInfo to update the exit block.
		// Create some fake block info for them to access.
		blockInfo := []blockInfo{
			{
				entry: entryBlock,
				exit:  entryBlock,
			},
		}
		b.blockInfo = blockInfo
		b.currentBlockInfo = &blockInfo[0]
	} else {
		blocks := b.fn.Blocks
		blockInfo := make([]blockInfo, len(blocks))
		for _, block := range b.fn.DomPreorder() {
			info := &blockInfo[block.Index]
			llvmBlock := b.ctx.AddBasicBlock(b.llvmFn, block.Comment)
			info.entry = llvmBlock
			info.exit = llvmBlock
		}
		b.blockInfo = blockInfo
		// Normal functions have an entry block.
		entryBlock = blockInfo[0].entry
	}
	b.SetInsertPointAtEnd(entryBlock)
	if b.Debug {
		b.setDebugLocation(b.fn.Pos())
	}

	if b.fn.Synthetic == "package initializer" {
		b.initPseudoFuncs = make(map[string]llvm.Metadata)

		// Create a fake 'inlined at' metadata node.
		// See setDebugLocation for details.
		alloca := b.CreateAlloca(b.uintptrType, "")
		b.initInlinedAt = alloca.InstructionDebugLoc()
		alloca.EraseFromParentAsInstruction()
	}

	// Load function parameters
	abi := b.getFunctionABI(b.fn.Signature, b.info.isExported())
	llvmParamIndex := 0
	if abi.indirectResult {
		b.indirectReturn = b.llvmFn.Param(llvmParamIndex)
		b.indirectReturn.SetName("return")
		llvmParamIndex++
	}
	for i, param := range b.fn.Params {
		llvmType := abi.params[i].llvmType
		if abi.params[i].indirect {
			llvmParam := b.llvmFn.Param(llvmParamIndex)
			llvmParam.SetName(param.Name())
			b.indirectValues[param] = llvmParam
			llvmParamIndex++
			continue
		}
		paramInfos := b.expandDirectFormalParamType(llvmType, param.Name(), param.Type())
		fields := make([]llvm.Value, 0, 1)
		for _, info := range paramInfos {
			param := b.llvmFn.Param(llvmParamIndex)
			param.SetName(info.name)
			fields = append(fields, param)
			llvmParamIndex++
		}
		b.locals[param] = b.collapseFormalParam(llvmType, fields)

		// Add debug information to this parameter (if available)
		if b.Debug && b.fn.Syntax() != nil {
			dbgParam := b.getLocalVariable(param.Object().(*types.Var), param.Type())
			loc := b.GetCurrentDebugLocation()
			fieldOffsets := b.expandFormalParamOffsets(llvmType)
			for i, field := range fields {
				b.insertDebugValuePiece(field, fieldOffsets[i], b.targetData.TypeAllocSize(llvmType), dbgParam, loc, entryBlock)
			}
			if !b.Optimized {
				// The registers describe the parameter until the slot is written.
				b.storeDebugSlot(param.Object().(*types.Var), b.locals[param], dbgParam, loc)
			}
		}
	}

	// Load free variables from the context. This is a closure (or bound
	// method).
	var context llvm.Value
	if !b.info.isExported() {
		context = b.llvmFn.LastParam()
		context.SetName("context")
	}
	if b.NeedsStackObjects {
		// Create a dummy alloca that will be used in runtime.trackPointer.
		// It is necessary to pass a dummy alloca to runtime.trackPointer
		// because runtime.trackPointer is replaced by an alloca store.
		b.stackChainAlloca = b.CreateAlloca(b.i8, "stackalloc")
	}

	if len(b.fn.FreeVars) != 0 {
		// Get a list of all variable types in the context.
		freeVarTypes := make([]llvm.Type, len(b.fn.FreeVars))
		for i, freeVar := range b.fn.FreeVars {
			freeVarTypes[i] = b.getLLVMType(freeVar.Type())
			if b.freeVarByValue(freeVar) {
				// Captured by value, the context holds the value itself.
				freeVarTypes[i] = b.getLLVMType(freeVar.Type().Underlying().(*types.Pointer).Elem())
			}
		}

		// Load each free variable from the context pointer.
		// A free variable is always a pointer when this is a closure, but it
		// can be another type when it is a wrapper for a bound method (these
		// wrappers are generated by the ssa package).
		if packedType, ok := b.packedIndirectType(freeVarTypes); ok {
			if b.NeedsStackObjects {
				// The context root ends at the last use once the function is inlined.
				b.trackPointer(context)
			}
			for i, freeVar := range b.fn.FreeVars {
				gep := b.CreateInBoundsGEP(packedType, context, []llvm.Value{
					llvm.ConstInt(b.i32, 0, false),
					llvm.ConstInt(b.i32, uint64(i), false),
				}, "")
				if b.isIndirectAggregate(freeVarTypes[i]) {
					// The context is never written, so it can be the storage.
					b.indirectValues[freeVar] = gep
					continue
				}
				val := b.CreateLoad(freeVarTypes[i], gep, "")
				b.locals[freeVar] = val
				if b.NeedsStackObjects {
					b.trackValue(val)
				}
			}
		} else {
			for i, val := range b.emitPointerUnpack(context, freeVarTypes) {
				b.locals[b.fn.FreeVars[i]] = val
				if b.NeedsStackObjects {
					// The context root ends at this load once the function is inlined.
					b.trackValue(val)
				}
			}
		}
	}

	if b.fn.Recover != nil {
		// This function has deferred function calls. Set some things up for
		// them.
		b.deferInitFunc()
	}

}

// createKeepAlive uses the storage the instruction loaded from, so its root
// stays live until the loaded values have been consumed.
func (b *builder) createKeepAlive(instr ssa.Instruction) {
	switch instr.(type) {
	case *ssa.Return, *ssa.Panic, *ssa.If, *ssa.Jump:
		// The block has ended, and no safe point follows in this function.
	default:
		for _, ptr := range b.keepAlive {
			b.CreateLoad(b.i8, ptr, "keepalive").SetVolatile(true)
		}
	}
	b.keepAlive = b.keepAlive[:0]
}

// createFunction builds the LLVM IR implementation for this function. The
// function must not yet be defined, otherwise this function will create a
// diagnostic.
func (b *builder) createFunction() {
	b.createFunctionStart(false)
	if len(b.blockInfo) == 0 && len(b.fn.Blocks) != 0 {
		// createFunctionStart reported an error (a redeclared function) and
		// built nothing, so there is no body to fill.
		return
	}

	// Find loops that zero a slice, to be replaced with a memset.
	clearLoops := findClearLoops(b.fn)
	ignoredAsmInstructions := b.omittedInlineAsmInstructions()

	isPkgInitFn := b.fn.Synthetic == "package initializer"
	var initCalls []*ssa.Call
	if isPkgInitFn {
		initCalls = b.initFuncCalls()
	}

	if b.Debug {
		b.findAllocVars()
	}

	// Fill blocks with instructions.
	b.loweringBody = true
	for _, block := range b.fn.DomPreorder() {
		if b.dumpSSA {
			fmt.Printf("%d: %s:\n", block.Index, block.Comment)
		}
		b.currentBlock = block
		b.currentBlockInfo = &b.blockInfo[block.Index]
		b.SetInsertPointAtEnd(b.currentBlockInfo.entry)
		if loop := clearLoops[block]; loop != nil {
			b.createClearLoop(loop, block)
			continue
		}
		instrs := block.Instrs
		if len(initCalls) != 0 && block == initCalls[0].Block() {
			// Leave out the init#N calls before the return.
			n := len(instrs) - 1 - len(initCalls)
			instrs = append(instrs[:n:n], instrs[len(instrs)-1])
		}
		for _, instr := range instrs {
			if ignoredAsmInstructions[instr] {
				continue
			}
			if instr, ok := instr.(*ssa.DebugRef); ok {
				if b.Debug {
					b.createDebugRef(instr)
				}
				continue
			}
			if b.dumpSSA {
				if val, ok := instr.(ssa.Value); ok && val.Name() != "" {
					fmt.Printf("\t%s = %s\n", val.Name(), val.String())
				} else {
					fmt.Printf("\t%s\n", instr.String())
				}
			}
			b.createInstruction(instr)
		}
		if b.fn.Name() == "init" && len(block.Instrs) == 0 {
			b.CreateRetVoid()
		}
	}
	b.loweringBody = false

	// The rundefers instruction needs to be created after all defer
	// instructions have been created. Otherwise it won't handle all defer
	// cases.
	for i, bb := range b.runDefersBlock {
		b.SetInsertPointAtEnd(bb)
		b.createRunDefers()
		b.CreateBr(b.afterDefersBlock[i])
	}

	if b.hasDeferFrame() {
		// Create the landing pad block, where execution continues after a
		// panic.
		b.createLandingPad()
	}

	// Resolve phi nodes
	phiBuilder := b.mod.NewBuilder()
	originalBuilder := b.Builder
	b.Builder = phiBuilder
	for _, phi := range b.phis {
		block := phi.ssa.Block()
		for i, edge := range phi.ssa.Edges {
			llvmBlock := b.blockInfo[block.Preds[i].Index].exit
			b.SetInsertPointBefore(llvmBlock.LastInstruction())
			llvmVal := b.getCallArgument(edge, b.isIndirectAggregate(b.getLLVMType(edge.Type())))
			phi.llvm.AddIncoming([]llvm.Value{llvmVal}, []llvm.BasicBlock{llvmBlock})
		}
	}
	b.Builder = originalBuilder
	phiBuilder.Dispose()

	if b.NeedsStackObjects {
		// Track phi nodes.
		for _, phi := range b.phis {
			if b.isOversizedAggregate(phi.ssa.Type()) {
				continue
			}
			insertPoint := llvm.NextInstruction(phi.llvm)
			for !insertPoint.IsAPHINode().IsNil() {
				insertPoint = llvm.NextInstruction(insertPoint)
			}
			b.SetInsertPointBefore(insertPoint)
			b.trackValue(phi.llvm)
		}
	}

	// Create anonymous functions (closures etc.).
	for _, sub := range b.fn.AnonFuncs {
		b := newBuilder(b.context, b.Builder, sub)
		b.llvmFn.SetLinkage(llvm.InternalLinkage)
		b.createFunction()
	}

	// Create wrapper function that can be called externally.
	if b.info.wasmExport != "" {
		b.createWasmExport()
	}

	if isPkgInitFn {
		b.splitInitVars(initCalls)
	}
}

// isInitFunc reports whether fn is an init#N function of a package.
func isInitFunc(fn *ssa.Function) bool {
	return fn.Parent() == nil && strings.HasPrefix(fn.Name(), "init#")
}

// initFuncCalls returns the init#N calls of the go/ssa package initializer.
// They must be the last instructions before its return.
func (b *builder) initFuncCalls() []*ssa.Call {
	var calls []*ssa.Call
	for _, block := range b.fn.Blocks {
		for _, instr := range block.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			callee := call.Call.StaticCallee()
			if callee != nil && callee.Pkg == b.fn.Pkg && isInitFunc(callee) {
				calls = append(calls, call)
			}
		}
	}
	if len(calls) == 0 {
		return nil
	}
	instrs := calls[0].Block().Instrs
	end := len(instrs) - 1
	_, ok := instrs[end].(*ssa.Return)
	for i, call := range calls {
		j := end - len(calls) + i
		ok = ok && j >= 0 && instrs[j] == ssa.Instruction(call)
	}
	if !ok {
		panic("init functions are not at the end of " + b.fn.RelString(nil))
	}
	return calls
}

// splitInitVars replaces <pkg>.init with a function that calls <pkg>.init$vars,
// the go/ssa package initializer without its init#N calls, then each init#N.
// With explicit unwind, <pkg>.init calls the init#N through <pkg>.init$funcs.
func (b *builder) splitInitVars(calls []*ssa.Call) {
	vars := b.llvmFn
	name := vars.Name()
	vars.SetName(name + "$vars")
	fn := llvm.AddFunction(b.mod, name, b.llvmFnType)
	fn.SetLinkage(vars.Linkage())
	fn.SetVisibility(vars.Visibility())
	fn.SetUnnamedAddr(true)
	b.addStandardAttributes(fn)
	vars.SetLinkage(llvm.InternalLinkage)
	vars.SetVisibility(llvm.DefaultVisibility)
	switch b.fn.Pkg.Pkg.Path() {
	case "runtime", "machine":
		// initHeap and other functions in package runtime read package variables
		// before runtime.initAll, so interp must evaluate runtime.init$vars completely.
		vars.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-noruntime", ""))
	}

	args := []llvm.Value{b.dataPtrUndef}
	var funcs llvm.Value
	if b.usesExplicitUnwind() && len(calls) != 0 {
		// Interp reverts a function that checks for unwind after an emitted
		// init#N. That revert must not include the call to <pkg>.init$vars.
		funcs = llvm.AddFunction(b.mod, name+"$funcs", b.llvmFnType)
		funcs.SetLinkage(llvm.InternalLinkage)
		funcs.SetUnnamedAddr(true)
		b.addStandardAttributes(funcs)
		b.lowerInitFunc(funcs, "$funcs", func() {
			b.createInitCalls(calls)
		})
	}
	b.lowerInitFunc(fn, "", func() {
		if len(calls) == 0 {
			b.createCall(b.llvmFnType, vars, args, "")
			return
		}
		b.createInvokeWithAnalysis(b.llvmFnType, vars, args, "", b.functionMayUnwind(b.fn), b.functionMaySuspend(b.fn))
		if funcs.IsNil() {
			b.createInitCalls(calls)
		} else {
			b.createCall(b.llvmFnType, funcs, args, "")
		}
	})
}

// createInitCalls calls each init#N. The last call needs no unwind check, as
// both of its branches return.
func (b *builder) createInitCalls(calls []*ssa.Call) {
	for i, call := range calls {
		fnType, callee := b.getFunction(call.Call.StaticCallee())
		if i == len(calls)-1 {
			b.createCall(fnType, callee, []llvm.Value{b.dataPtrUndef}, "")
		} else {
			b.createInvoke(fnType, callee, []llvm.Value{b.dataPtrUndef}, "", &call.Call)
		}
	}
}

// lowerInitFunc fills fn with the calls of body and a return. createFunction
// lowers calls the same way, with the unwind check of the current unwind mode.
func (b *builder) lowerInitFunc(fn llvm.Value, suffix string, body func()) {
	llvmFn, unwindReturn, info := b.llvmFn, b.unwindReturn, b.currentBlockInfo
	b.llvmFn, b.unwindReturn, b.currentBlockInfo = fn, llvm.BasicBlock{}, &blockInfo{}
	b.SetInsertPointAtEnd(b.ctx.AddBasicBlock(fn, "entry"))
	difunc := llvm.Metadata{}
	if b.Debug {
		difunc = b.attachDebugInfoRaw(b.fn, fn, suffix, b.packageDir, 0)
	}
	b.SetCurrentDebugLocation(0, 0, difunc, llvm.Metadata{})
	b.loweringBody = true
	body()
	b.CreateRetVoid()
	b.loweringBody = false
	b.llvmFn, b.unwindReturn, b.currentBlockInfo = llvmFn, unwindReturn, info
}

// posser is an interface that's implemented by both ssa.Value and
// ssa.Instruction. It is implemented by everything that has a Pos() method,
// which is all that getPos() needs.
type posser interface {
	Pos() token.Pos
}

// getPos returns position information for a ssa.Value or ssa.Instruction.
//
// Not all instructions have position information, especially when they're
// implicit (such as implicit casts or implicit returns at the end of a
// function). In these cases, it makes sense to try a bit harder to guess what
// the position really should be.
func getPos(val posser) token.Pos {
	pos := val.Pos()
	if pos != token.NoPos {
		// Easy: position is known.
		return pos
	}

	// No position information is known.
	switch val := val.(type) {
	case *ssa.MakeInterface:
		return getPos(val.X)
	case *ssa.MakeClosure:
		return val.Fn.(*ssa.Function).Pos()
	case *ssa.Return:
		syntax := val.Parent().Syntax()
		if syntax != nil {
			// non-synthetic
			return syntax.End()
		}
		return token.NoPos
	case *ssa.FieldAddr:
		return getPos(val.X)
	case *ssa.IndexAddr:
		return getPos(val.X)
	case *ssa.Slice:
		return getPos(val.X)
	case *ssa.Store:
		return getPos(val.Addr)
	case *ssa.Extract:
		return getPos(val.Tuple)
	default:
		// This is reachable, for example with *ssa.Const, *ssa.If, and
		// *ssa.Jump. They might be implemented in some way in the future.
		return token.NoPos
	}
}

// createInstruction builds the LLVM IR equivalent instructions for the
// particular Go SSA instruction.
func (b *builder) createInstruction(instr ssa.Instruction) {
	if b.Debug {
		b.setDebugLocation(getPos(instr))
	}
	if b.NeedsStackObjects {
		// Loads made outside an instruction may not dominate this one.
		b.keepAlive = b.keepAlive[:0]
		defer b.createKeepAlive(instr)
	}

	switch instr := instr.(type) {
	case ssa.Value:
		if bin, ok := instr.(*ssa.BinOp); ok && b.isFusedStringConcat(bin) {
			// Created as part of the concatenation that uses it.
			return
		}
		if call, ok := instr.(*ssa.Call); ok {
			b.markReflectMethodUse(&call.Call)
		}
		if value, err := b.createExpr(instr); err != nil {
			// This expression could not be parsed. Add the error to the list
			// of diagnostics and continue with an undef value.
			// The resulting IR will be incorrect (but valid). However,
			// compilation can proceed which is useful because there may be
			// more compilation errors which can then all be shown together to
			// the user.
			b.diagnostics = append(b.diagnostics, err)
			b.locals[instr] = llvm.Undef(b.getLLVMType(instr.Type()))
		} else {
			b.setValue(instr, value)
			if alloc, ok := instr.(*ssa.Alloc); ok && b.Debug {
				b.createAllocDebugValue(alloc, value)
			}
		}
	case *ssa.DebugRef:
		// ignore
	case *ssa.Defer:
		b.markReflectMethodUse(&instr.Call)
		b.createDefer(instr)
	case *ssa.Go:
		b.markReflectMethodUse(&instr.Call)
		// Start a new goroutine.
		b.createGo(instr)
	case *ssa.If:
		cond := b.getValue(instr.Cond, getPos(instr))
		block := instr.Block()
		blockThen := b.blockInfo[block.Succs[0].Index].entry
		blockElse := b.blockInfo[block.Succs[1].Index].entry
		b.CreateCondBr(cond, blockThen, blockElse)
	case *ssa.Jump:
		blockJump := b.blockInfo[instr.Block().Succs[0].Index].entry
		b.CreateBr(blockJump)
	case *ssa.MapUpdate:
		m := b.getValue(instr.Map, getPos(instr))
		mapType := instr.Map.Type().Underlying().(*types.Map)
		b.createMapUpdate(mapType.Key(), m, instr.Key, instr.Value, instr.Pos())
	case *ssa.Panic:
		value := b.getValue(instr.X, getPos(instr))
		b.createRuntimeInvoke("_panic", []llvm.Value{value}, "")
		b.createUnwindReturnOrUnreachable()
	case *ssa.Return:
		if b.hasDeferFrame() {
			b.createRuntimeCall("destroyDeferFrame", []llvm.Value{b.deferFrame}, "")
			if b.usesReturnUnwind() {
				b.createUnwindCheck(false)
			}
		}
		b.createReturn(instr.Results, getPos(instr))
	case *ssa.RunDefers:
		// Note where we're going to put the rundefers block
		run := b.insertBasicBlock("rundefers.block")
		b.CreateBr(run)
		b.runDefersBlock = append(b.runDefersBlock, run)

		after := b.insertBasicBlock("rundefers.after")
		b.SetInsertPointAtEnd(after)
		b.afterDefersBlock = append(b.afterDefersBlock, after)
	case *ssa.Send:
		b.createChanSend(instr)
	case *ssa.Store:
		if alloc, ok := instr.Addr.(*ssa.Alloc); ok && b.capturedStore(alloc) == instr {
			// Captured by value, the value is passed on directly.
			return
		}
		llvmAddr := b.getValue(instr.Addr, getPos(instr))
		b.createNilCheck(instr.Addr, llvmAddr, "store")
		llvmType := b.getLLVMType(instr.Val.Type())
		if b.targetData.TypeAllocSize(llvmType) == 0 {
			// nothing to store
			return
		}
		b.storeValue(llvmAddr, instr.Val)
	default:
		b.addError(instr.Pos(), "unknown instruction: "+instr.String())
	}
}

func (b *builder) inReflectPackage() bool {
	pkg := b.fn.Pkg
	if pkg == nil && b.fn.Origin() != nil {
		pkg = b.fn.Origin().Pkg
	}
	var callerPkg *types.Package
	if pkg != nil {
		callerPkg = pkg.Pkg
	} else if recv := b.fn.Signature.Recv(); recv != nil {
		receiver := types.Unalias(recv.Type())
		if pointer, ok := receiver.(*types.Pointer); ok {
			receiver = types.Unalias(pointer.Elem())
		}
		if named, ok := receiver.(*types.Named); ok {
			callerPkg = named.Obj().Pkg()
		}
	}
	return callerPkg != nil && (callerPkg.Path() == "reflect" || callerPkg.Path() == "internal/reflectlite")
}

func (b *builder) markReflectMethodUse(call *ssa.CallCommon) {
	b.markReflectMethodUseFor(call, b.llvmFn)
}

func (b *builder) markReflectMethodUseFor(call *ssa.CallCommon, target llvm.Value) {
	if b.inReflectPackage() {
		return
	}

	var method *types.Func
	if call.IsInvoke() {
		method = call.Method
	} else if callee := call.StaticCallee(); callee != nil {
		if object := callee.Object(); object != nil {
			method, _ = object.(*types.Func)
		}
	}
	if method == nil || method.Pkg() == nil {
		return
	}
	if method.Name() == "StructOf" {
		if !call.IsInvoke() && method.Pkg().Path() == "reflect" {
			target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-structof", ""))
			target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-makefunc", ""))
			target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-method", ""))
		}
		return
	}
	if !isReflectMethodLookup(method.Name()) {
		return
	}
	if method.Pkg().Path() != "reflect" {
		recv := method.Type().(*types.Signature).Recv()
		if recv == nil || !types.IsInterface(recv.Type()) || !b.canInvokeReflectMethod(method) {
			return
		}
	}
	// Method sets reference synthetic promotion wrappers even when they are
	// never called. Mark the call sites instead of the wrappers.
	if b.fn.Pkg == nil && b.fn.Signature.Recv() != nil && b.fn.Object() == method {
		return
	}
	target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-makefunc", ""))
	switch method.Name() {
	case "MethodByName":
		if len(call.Args) == 0 {
			break
		}
		if name, ok := call.Args[len(call.Args)-1].(*ssa.Const); ok && name.Value.Kind() == constant.String {
			var names []string
			if attr := target.GetStringAttributeAtIndex(-1, "tinygo-reflect-method-names"); !attr.IsNil() {
				names = strings.Fields(attr.GetStringValue())
			}
			methodName := constant.StringVal(name.Value)
			if isReflectMethodLookup(methodName) {
				break
			}
			if token.IsIdentifier(methodName) && token.IsExported(methodName) {
				names = append(names, methodName)
			}
			sort.Strings(names)
			names = slices.Compact(names)
			target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-method-names", strings.Join(names, " ")))
			return
		}
	}
	target.AddFunctionAttr(b.ctx.CreateStringAttribute("tinygo-reflect-method", ""))
}

// isReflectMethodLookup reports whether name is a reflect method that looks up
// methods by index or name at run time.
func isReflectMethodLookup(name string) bool {
	switch name {
	case "Method", "MethodByName", "Methods":
		return true
	default:
		return false
	}
}

func (b *builder) canInvokeReflectMethod(method *types.Func) bool {
	pkg := b.program.ImportedPackage("reflect")
	if pkg == nil {
		return false
	}
	for _, name := range []string{"Type", "Value"} {
		obj, _, _ := types.LookupFieldOrMethod(pkg.Pkg.Scope().Lookup(name).Type(), false, pkg.Pkg, method.Name())
		if obj != nil && types.Identical(obj.Type(), method.Type()) {
			return true
		}
	}
	return false
}

func (b *builder) markReflectFunctionValue(fn *ssa.Function, value llvm.Value) {
	call := &ssa.CallCommon{Value: fn}
	b.markReflectMethodUse(call)
	b.markReflectMethodUseFor(call, value)
}

func (b *builder) setValue(value ssa.Value, llvmValue llvm.Value) {
	if b.isAggregateValue(value.Type()) && !llvmValue.IsNil() && llvmValue.Type().TypeKind() == llvm.PointerTypeKind {
		b.indirectValues[value] = llvmValue
		return
	}
	b.locals[value] = llvmValue
	if len(*value.Referrers()) != 0 && b.NeedsStackObjects {
		b.trackExpr(value, llvmValue)
	}
}

func (b *builder) createReturn(results []ssa.Value, pos token.Pos) {
	if len(results) == 0 {
		b.CreateRetVoid()
	} else if !b.indirectReturn.IsNil() {
		if len(results) == 1 {
			b.storeValue(b.indirectReturn, results[0])
		} else {
			returnType := b.getLLVMResultType(b.fn.Signature)
			for i, result := range results {
				fieldPtr := b.CreateStructGEP(returnType, b.indirectReturn, i, "")
				b.storeValue(fieldPtr, result)
			}
		}
		b.CreateRetVoid()
	} else if len(results) == 1 {
		b.CreateRet(b.getValue(results[0], pos))
	} else {
		result := llvm.ConstNull(b.llvmFn.GlobalValueType().ReturnType())
		for i, value := range results {
			result = b.CreateInsertValue(result, b.getValue(value, pos), i, "")
		}
		b.CreateRet(result)
	}
}

func (c *context) isOversizedAggregate(typ types.Type) bool {
	if !c.isAggregateValue(typ) {
		return false
	}
	return c.isIndirectAggregate(c.getLLVMType(typ))
}

func (c *context) isAggregateValue(typ types.Type) bool {
	if tuple, ok := typ.(*types.Tuple); ok {
		for v := range tuple.Variables() {
			if !isLLVMValueType(v.Type()) {
				return false
			}
		}
	} else {
		switch typ.Underlying().(type) {
		case *types.Array, *types.Struct:
		default:
			return false
		}
		if !isLLVMValueType(typ) {
			return false
		}
	}
	return true
}

func (b *builder) getValuePointer(value ssa.Value) llvm.Value {
	if ptr, ok := b.indirectValues[value]; ok {
		return ptr
	}
	llvmType := b.getLLVMType(value.Type())
	ptr := b.createIndirectStorage(llvmType, value.Name())
	if c, ok := value.(*ssa.Const); ok && c.Value == nil {
		// createIndirectStorage returns zeroed memory.
		return ptr
	}
	b.storeValue(ptr, value)
	return ptr
}

// isUntypedNil reports whether v is a constant of type untyped nil.
func isUntypedNil(v ssa.Value) bool {
	basic, ok := v.Type().(*types.Basic)
	return ok && basic.Kind() == types.UntypedNil
}

func (c *context) isMemComparison(expr *ssa.BinOp) bool {
	if expr.Op != token.EQL && expr.Op != token.NEQ {
		return false
	}
	return directEqualCost(expr.X.Type()) > maxDirectEqualCost || c.isOversizedAggregate(expr.X.Type())
}

func directEqualCost(t types.Type) uint64 {
	switch t := t.(type) {
	case *types.Basic:
		switch t.Kind() {
		case types.Complex64, types.Complex128:
			return 2
		}
	case *types.Array:
		return directEqualCost(t.Elem()) * uint64(t.Len())
	case *types.Struct:
		var cost uint64
		for field := range t.Fields() {
			if field.Name() == "_" {
				// Blank ident fields are excluded from comparisons.
				continue
			}
			cost += directEqualCost(field.Type())
		}
		return cost
	case *types.Alias, *types.Named:
		return directEqualCost(t.Underlying())
	}
	return 1
}

// TODO: This is entirely arbitrary.
const maxDirectEqualCost = 4

// isRangeLoopCompare returns whether expr is the (index + 1) < len(slice) test
// of rangeIndexed in golang.org/x/tools/go/ssa. Neither side is ever negative.
func isRangeLoopCompare(expr *ssa.BinOp) bool {
	if expr.Op != token.LSS || expr.Block().Comment != "rangeindex.loop" {
		return false
	}
	call, ok := expr.Y.(*ssa.Call)
	if !ok {
		return false
	}
	if builtin, ok := call.Call.Value.(*ssa.Builtin); !ok || builtin.Name() != "len" {
		return false
	}
	next, ok := expr.X.(*ssa.BinOp)
	if !ok || next.Op != token.ADD {
		return false
	}
	if _, ok := next.X.(*ssa.Phi); !ok {
		return false
	}
	one, ok := next.Y.(*ssa.Const)
	return ok && one.Int64() == 1
}

func (c *context) canUseDereferencePointer(unop *ssa.UnOp) bool {
	if !isDereference(unop) {
		return false
	}
	comparison := adjacentComparison(unop, isDereference)
	if comparison == nil || !c.isMemComparison(comparison) {
		return false
	}
	if c.isOversizedAggregate(unop.Type()) {
		for _, referrer := range *unop.Referrers() {
			if dbg, ok := referrer.(*ssa.DebugRef); ok && !dbg.IsAddr {
				if _, ok := dbg.Object().(*types.Var); ok {
					return false
				}
			}
		}
	}
	return true
}

func isDereference(value ssa.Value) bool {
	unop, ok := value.(*ssa.UnOp)
	return ok && unop.Op == token.MUL
}

// adjacentComparison returns the only binary operation that uses instr, if
// only debug refs and other operands accepted by operandOK run in between.
func adjacentComparison(instr ssa.Instruction, operandOK func(ssa.Value) bool) *ssa.BinOp {
	value, ok := instr.(ssa.Value)
	if !ok {
		return nil
	}
	referrers := value.Referrers()
	if referrers == nil {
		return nil
	}
	var comparison *ssa.BinOp
	for _, referrer := range *referrers {
		switch referrer := referrer.(type) {
		case *ssa.DebugRef:
		case *ssa.BinOp:
			if comparison != nil {
				return nil
			}
			comparison = referrer
		default:
			return nil
		}
	}
	if comparison == nil || instr.Block() != comparison.Block() {
		return nil
	}

	found := false
	for _, instruction := range instr.Block().Instrs {
		if !found {
			found = instruction == instr
			continue
		}
		if instruction == comparison {
			return comparison
		}
		switch instruction := instruction.(type) {
		case *ssa.DebugRef:
		case ssa.Value:
			if comparison.X != instruction && comparison.Y != instruction || !operandOK(instruction) {
				return nil
			}
		default:
			return nil
		}
	}
	return nil
}

func (b *builder) getCallArgument(value ssa.Value, indirect bool) llvm.Value {
	if indirect {
		return b.getValuePointer(value)
	}
	return b.getValue(value, getPos(value))
}

func (b *builder) createIndirectStorage(typ llvm.Type, name string) llvm.Value {
	// Use runtime.alloc here so storage that escapes remains valid. The
	// allocation optimizer moves bounded non-escaping storage to the stack.
	size := llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(typ), false)
	layout := b.createObjectLayout(typ, b.fn.Pos())
	ptr := b.createAlloc(size, layout, b.targetData.ABITypeAlignment(typ), name)
	if !aggregateValueCountExceeds(typ, maxStackCapAggregateValues) {
		// Aggregates this small used to be SSA values in stack slots of any size.
		ptr.SetMetadata(b.ctx.MDKindID("tinygo.nostackcap"), b.ctx.MDNode(nil))
	}
	if b.NeedsStackObjects {
		b.trackPointer(ptr)
	}
	return ptr
}

func (b *builder) copyIndirectAggregate(dst, src llvm.Value, typ llvm.Type) {
	size := llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(typ), false)
	b.createMemCopy("memcpy", dst, src, size)
}

func (b *builder) storeValue(dst llvm.Value, value ssa.Value) {
	typ := b.getLLVMType(value.Type())
	if _, ok := value.(*ssa.Const); ok && b.isIndirectAggregate(typ) {
		b.zeroIndirectStorage(dst, typ)
	} else if src, ok := b.indirectValues[value]; ok {
		b.copyIndirectAggregate(dst, src, typ)
	} else {
		b.CreateStore(b.getValue(value, getPos(value)), dst)
	}
}

func (b *builder) copyToIndirectStorage(src llvm.Value, typ llvm.Type, name string) llvm.Value {
	dst := b.createIndirectStorage(typ, name)
	b.copyIndirectAggregate(dst, src, typ)
	return dst
}

func (b *builder) loadFromStorage(ptr llvm.Value, typ types.Type, name string) llvm.Value {
	llvmType := b.getLLVMType(typ)
	if b.isIndirectAggregate(llvmType) {
		return b.copyToIndirectStorage(ptr, llvmType, name)
	}
	return b.CreateLoad(llvmType, ptr, name)
}

func (b *builder) getValueField(value ssa.Value, index int, resultType types.Type, name string) llvm.Value {
	if !b.isAggregateValue(value.Type()) {
		return llvm.Value{}
	}
	valueType := b.getLLVMType(value.Type())
	if _, indirect := b.indirectValues[value]; !indirect && !b.isIndirectAggregate(valueType) {
		return llvm.Value{}
	}
	fieldPtr := b.CreateStructGEP(valueType, b.getValuePointer(value), index, "")
	return b.loadFromStorage(fieldPtr, resultType, name)
}

func (b *builder) zeroIndirectStorage(ptr llvm.Value, typ llvm.Type) {
	memset := b.getMemsetFunc()
	b.createCall(memset.GlobalValueType(), memset, []llvm.Value{
		ptr,
		llvm.ConstInt(b.i8, 0, false),
		llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(typ), false),
		b.i1False,
	}, "")
}

type valueStorage struct {
	ptr, size llvm.Value
	temporary bool
}

func (b *builder) getValueStorage(value ssa.Value, name string) valueStorage {
	typ := b.getLLVMType(value.Type())
	if b.isIndirectAggregate(typ) {
		return valueStorage{ptr: b.getValuePointer(value)}
	}
	ptr, size := b.createTemporaryAlloca(typ, name)
	b.storeValue(ptr, value)
	return valueStorage{ptr: ptr, size: size, temporary: true}
}

func (b *builder) endValueStorage(storage valueStorage) {
	if storage.temporary {
		b.emitLifetimeEnd(storage.ptr, storage.size)
	}
}

type runtimeValueResult struct {
	valueType  llvm.Type
	resultType llvm.Type
	result     llvm.Value
	valuePtr   llvm.Value
	valueSize  llvm.Value
	temporary  bool
	zero       bool
	commaOk    bool
}

func (b *builder) createRuntimeValueResult(valueType llvm.Type, commaOk, zeroAsNull bool, name string) runtimeValueResult {
	result := runtimeValueResult{
		valueType:  valueType,
		resultType: valueType,
		valueSize:  llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(valueType), false),
		commaOk:    commaOk,
	}
	if commaOk {
		result.resultType = b.ctx.StructType([]llvm.Type{valueType, b.i1}, false)
	}
	if b.isIndirectAggregate(result.resultType) {
		result.result = b.createIndirectStorage(result.resultType, name+".result")
		result.valuePtr = result.result
		if commaOk {
			result.valuePtr = b.CreateStructGEP(result.resultType, result.result, 0, "")
		}
		return result
	}
	if zeroAsNull && b.targetData.TypeAllocSize(valueType) == 0 {
		result.valuePtr = b.dataPtrNull
		result.zero = true
		return result
	}
	result.valuePtr, result.valueSize = b.createTemporaryAlloca(valueType, name+".value")
	result.temporary = true
	return result
}

func (r runtimeValueResult) finish(b *builder, commaOk llvm.Value, name string) llvm.Value {
	if !r.result.IsNil() {
		if r.commaOk {
			b.CreateStore(commaOk, b.CreateStructGEP(r.resultType, r.result, 1, ""))
		}
		return r.result
	}

	var value llvm.Value
	if r.zero {
		value = llvm.ConstNull(r.valueType)
	} else {
		value = b.CreateLoad(r.valueType, r.valuePtr, name)
	}
	if r.temporary {
		b.emitLifetimeEnd(r.valuePtr, r.valueSize)
	}
	if !r.commaOk {
		return value
	}
	result := llvm.Undef(r.resultType)
	result = b.CreateInsertValue(result, value, 0, "")
	return b.CreateInsertValue(result, commaOk, 1, "")
}

// createBuiltin lowers a builtin Go function (append, close, delete, etc.) to
// LLVM IR. It uses runtime calls for some builtins.
func (b *builder) createBuiltin(argTypes []types.Type, argValues []llvm.Value, callName string, pos token.Pos) (llvm.Value, error) {
	switch callName {
	case "append":
		src := argValues[0]
		elems := argValues[1]
		srcBuf := b.CreateExtractValue(src, 0, "append.srcBuf")
		srcLen := b.CreateExtractValue(src, 1, "append.srcLen")
		srcCap := b.CreateExtractValue(src, 2, "append.srcCap")
		elemsBuf := b.CreateExtractValue(elems, 0, "append.elemsBuf")
		elemsLen := b.CreateExtractValue(elems, 1, "append.elemsLen")
		elemType := b.getLLVMType(argTypes[0].Underlying().(*types.Slice).Elem())
		elemSize := llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(elemType), false)
		elemLayout := b.createObjectLayout(elemType, pos)
		result := b.createRuntimeCall("sliceAppend", []llvm.Value{srcBuf, elemsBuf, srcLen, srcCap, elemsLen, elemSize, elemLayout}, "append.new")
		newPtr := b.CreateExtractValue(result, 0, "append.newPtr")
		newLen := b.CreateExtractValue(result, 1, "append.newLen")
		newCap := b.CreateExtractValue(result, 2, "append.newCap")
		newSlice := llvm.Undef(src.Type())
		newSlice = b.CreateInsertValue(newSlice, newPtr, 0, "")
		newSlice = b.CreateInsertValue(newSlice, newLen, 1, "")
		newSlice = b.CreateInsertValue(newSlice, newCap, 2, "")
		return newSlice, nil
	case "cap":
		value := argValues[0]
		var llvmCap llvm.Value
		switch argTypes[0].Underlying().(type) {
		case *types.Chan:
			llvmCap = b.createRuntimeCall("chanCap", []llvm.Value{value}, "cap")
		case *types.Slice:
			llvmCap = b.CreateExtractValue(value, 2, "cap")
		default:
			return llvm.Value{}, b.makeError(pos, "todo: cap: unknown type")
		}
		if b.targetData.TypeAllocSize(llvmCap.Type()) < b.targetData.TypeAllocSize(b.intType) {
			llvmCap = b.CreateZExt(llvmCap, b.intType, "len.int")
		}
		return llvmCap, nil
	case "close":
		b.createChanClose(argValues[0])
		return llvm.Value{}, nil
	case "complex":
		r := argValues[0]
		i := argValues[1]
		t := argTypes[0].Underlying().(*types.Basic)
		var cplx llvm.Value
		switch t.Kind() {
		case types.Float32:
			cplx = llvm.Undef(b.ctx.StructType([]llvm.Type{b.ctx.FloatType(), b.ctx.FloatType()}, false))
		case types.Float64:
			cplx = llvm.Undef(b.ctx.StructType([]llvm.Type{b.ctx.DoubleType(), b.ctx.DoubleType()}, false))
		default:
			return llvm.Value{}, b.makeError(pos, "unsupported type in complex builtin: "+t.String())
		}
		cplx = b.CreateInsertValue(cplx, r, 0, "")
		cplx = b.CreateInsertValue(cplx, i, 1, "")
		return cplx, nil
	case "clear":
		value := argValues[0]
		switch typ := argTypes[0].Underlying().(type) {
		case *types.Slice:
			b.createSliceClear(value, typ.Elem())
			return llvm.Value{}, nil
		case *types.Map:
			m := argValues[0]
			b.createMapClear(m)
			return llvm.Value{}, nil
		default:
			return llvm.Value{}, b.makeError(pos, "unsupported type in clear builtin: "+typ.String())
		}
	case "copy":
		dst := argValues[0]
		src := argValues[1]
		// Fetch the lengths.
		dstLen := b.CreateExtractValue(dst, 1, "copy.dstLen")
		srcLen := b.CreateExtractValue(src, 1, "copy.srcLen")
		// Find the minimum of the lengths.
		minFuncName := "llvm.umin.i" + strconv.Itoa(b.ptrBits)
		minFunc := b.mod.NamedFunction(minFuncName)
		if minFunc.IsNil() {
			fnType := llvm.FunctionType(b.uintptrType, []llvm.Type{b.uintptrType, b.uintptrType}, false)
			minFunc = llvm.AddFunction(b.mod, minFuncName, fnType)
		}
		minLen := b.CreateCall(minFunc.GlobalValueType(), minFunc, []llvm.Value{dstLen, srcLen}, "copy.n")
		// Multiply the length by the element size.
		elemType := b.getLLVMType(argTypes[0].Underlying().(*types.Slice).Elem())
		elemSize := llvm.ConstInt(b.uintptrType, b.targetData.TypeAllocSize(elemType), false)
		// NOTE: This is also NSW when uintptr is int, but we can only choose one through the C API?
		size := b.CreateNUWMul(minLen, elemSize, "copy.size")
		// Fetch the pointers.
		dstBuf := b.CreateExtractValue(dst, 0, "copy.dstPtr")
		srcBuf := b.CreateExtractValue(src, 0, "copy.srcPtr")
		// Create a memcpy.
		call := b.createMemCopy("memmove", dstBuf, srcBuf, size)
		align := b.targetData.ABITypeAlignment(elemType)
		if align > 1 {
			// Apply the type's alignment to the arguments.
			// LLVM sometimes turns constant-length moves into loads and stores.
			// It may use this alignment for the created loads and stores.
			alignAttr := b.ctx.CreateEnumAttribute(llvm.AttributeKindID("align"), uint64(align))
			call.AddCallSiteAttribute(1, alignAttr)
			call.AddCallSiteAttribute(2, alignAttr)
		}
		// Extend and return the copied length.
		if b.targetData.TypeAllocSize(minLen.Type()) < b.targetData.TypeAllocSize(b.intType) {
			minLen = b.CreateZExt(minLen, b.intType, "copy.n.zext")
		}
		return minLen, nil
	case "delete":
		m := argValues[0]
		key := argValues[1]
		return llvm.Value{}, b.createMapDelete(argTypes[1], m, key, pos)
	case "imag":
		cplx := argValues[0]
		return b.CreateExtractValue(cplx, 1, "imag"), nil
	case "len":
		value := argValues[0]
		var llvmLen llvm.Value
		switch argTypes[0].Underlying().(type) {
		case *types.Basic, *types.Slice:
			// string or slice
			llvmLen = b.CreateExtractValue(value, 1, "len")
		case *types.Chan:
			llvmLen = b.createRuntimeCall("chanLen", []llvm.Value{value}, "len")
		case *types.Map:
			llvmLen = b.createRuntimeCall("hashmapLen", []llvm.Value{value}, "len")
		default:
			return llvm.Value{}, b.makeError(pos, "todo: len: unknown type")
		}
		if b.targetData.TypeAllocSize(llvmLen.Type()) < b.targetData.TypeAllocSize(b.intType) {
			llvmLen = b.CreateZExt(llvmLen, b.intType, "len.int")
		}
		return llvmLen, nil
	case "min", "max":
		// min and max builtins, added in Go 1.21.
		// Find the corresponding intrinsic name.
		ty := argTypes[0].Underlying().(*types.Basic)
		llvmType := b.getLLVMType(ty)
		info := ty.Info()
		var prefix, delimeter, typeName string
		if info&types.IsInteger != 0 {
			// This is an integer value.
			// Use the LLVM int min/max intrinsics.
			prefix = "llvm.s"
			if info&types.IsUnsigned != 0 {
				prefix = "llvm.u"
			}
			delimeter = ".i"
			typeName = strconv.Itoa(llvmType.IntTypeWidth())
		} else {
			switch ty.Kind() {
			case types.String:
				// Strings do not have an equivalent intrinsic.
				// Implement with compares and selects.
				tok := token.LSS
				if callName == "max" {
					tok = token.GTR
				}
				result := argValues[0]
				typ := argTypes[0]
				for _, arg := range argValues[1:] {
					cmp, err := b.createBinOp(tok, typ, typ, result, arg, pos)
					if err != nil {
						return result, err
					}
					result = b.CreateSelect(cmp, result, arg, "")
				}
				return result, nil
			case types.Float32:
				typeName = "f32"
			case types.Float64:
				typeName = "f64"
			default:
				return llvm.Value{}, b.makeError(pos, "todo: min/max: unknown type")
			}
			// There are a few edge cases with floating point min/max:
			// min(-0.0, +0.0) = -0.0
			// min(NaN, number) = NaN
			// The llvm.minimum.*/llvm.maximum.* intrinsics match this behavior.
			// Neither Go nor LLVM defines the bit representation of resulting NaNs.
			prefix = "llvm."
			delimeter = "imum."
		}
		intrinsicName := prefix + callName + delimeter + typeName
		// Find or create the intrinsic.
		llvmFn := b.mod.NamedFunction(intrinsicName)
		if llvmFn.IsNil() {
			fnType := llvm.FunctionType(llvmType, []llvm.Type{llvmType, llvmType}, false)
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, fnType)
		}
		// Call the intrinsic repeatedly to merge the arguments.
		callType := llvmFn.GlobalValueType()
		result := argValues[0]
		for _, arg := range argValues[1:] {
			result = b.CreateCall(callType, llvmFn, []llvm.Value{result, arg}, "")
		}
		return result, nil
	case "panic":
		// This is rare, but happens in "defer panic()".
		b.createRuntimeInvoke("_panic", argValues, "")
		return llvm.Value{}, nil
	case "print", "println":
		b.createRuntimeCall("printlock", nil, "")
		for i, value := range argValues {
			if i >= 1 && callName == "println" {
				b.createRuntimeCall("printspace", nil, "")
			}
			typ := argTypes[i].Underlying()
			switch typ := typ.(type) {
			case *types.Basic:
				switch typ.Kind() {
				case types.String, types.UntypedString:
					b.createRuntimeCall("printstring", []llvm.Value{value}, "")
				case types.Uintptr:
					b.createRuntimeCall("printptr", []llvm.Value{value}, "")
				case types.UnsafePointer:
					ptrValue := b.CreatePtrToInt(value, b.uintptrType, "")
					b.createRuntimeCall("printptr", []llvm.Value{ptrValue}, "")
				default:
					// runtime.print{int,uint}{8,16,32,64}
					if typ.Info()&types.IsInteger != 0 {
						name := "print"
						if typ.Info()&types.IsUnsigned != 0 {
							name += "uint"
						} else {
							name += "int"
						}
						name += strconv.FormatUint(b.targetData.TypeAllocSize(value.Type())*8, 10)
						b.createRuntimeCall(name, []llvm.Value{value}, "")
					} else if typ.Kind() == types.Bool {
						b.createRuntimeCall("printbool", []llvm.Value{value}, "")
					} else if typ.Kind() == types.Float32 {
						b.createRuntimeCall("printfloat32", []llvm.Value{value}, "")
					} else if typ.Kind() == types.Float64 {
						b.createRuntimeCall("printfloat64", []llvm.Value{value}, "")
					} else if typ.Kind() == types.Complex64 {
						b.createRuntimeCall("printcomplex64", []llvm.Value{value}, "")
					} else if typ.Kind() == types.Complex128 {
						b.createRuntimeCall("printcomplex128", []llvm.Value{value}, "")
					} else {
						return llvm.Value{}, b.makeError(pos, "unknown basic arg type: "+typ.String())
					}
				}
			case *types.Interface:
				b.createRuntimeCall("printitf", []llvm.Value{value}, "")
			case *types.Map:
				b.createRuntimeCall("printmap", []llvm.Value{value}, "")
			case *types.Pointer:
				ptrValue := b.CreatePtrToInt(value, b.uintptrType, "")
				b.createRuntimeCall("printptr", []llvm.Value{ptrValue}, "")
			case *types.Slice:
				bufptr := b.CreateExtractValue(value, 0, "")
				buflen := b.CreateExtractValue(value, 1, "")
				bufcap := b.CreateExtractValue(value, 2, "")
				ptrValue := b.CreatePtrToInt(bufptr, b.uintptrType, "")
				b.createRuntimeCall("printslice", []llvm.Value{ptrValue, buflen, bufcap}, "")
			default:
				return llvm.Value{}, b.makeError(pos, "unknown arg type: "+typ.String())
			}
		}
		if callName == "println" {
			b.createRuntimeCall("printnl", nil, "")
		}
		b.createRuntimeCall("printunlock", nil, "")
		return llvm.Value{}, nil // print() or println() returns void
	case "real":
		cplx := argValues[0]
		return b.CreateExtractValue(cplx, 0, "real"), nil
	case "recover":
		useParentFrame := b.i1False
		if b.hasDeferFrame() {
			// recover() should return the panic value of the parent function,
			// not of the current function.
			useParentFrame = b.i1True
		}
		// Prevent inlining of functions that call recover(), matching the
		// Go compiler's behavior. If this function were inlined into a
		// deferred function, recover() would incorrectly succeed because
		// the inlined code runs in the deferred function's context.
		noinline := b.ctx.CreateEnumAttribute(llvm.AttributeKindID("noinline"), 0)
		b.llvmFn.AddFunctionAttr(noinline)
		return b.createRuntimeCall("_recover", []llvm.Value{useParentFrame}, ""), nil
	case "ssa:wrapnilchk":
		// TODO: do an actual nil check?
		return argValues[0], nil

	// Builtins from the unsafe package.
	case "Add": // unsafe.Add
		// This is basically just a GEP operation.
		// Note: the pointer is always of type *i8.
		ptr := argValues[0]
		len := argValues[1]
		return b.CreateGEP(b.i8, ptr, []llvm.Value{len}, ""), nil
	case "Alignof": // unsafe.Alignof
		align := b.targetData.ABITypeAlignment(argValues[0].Type())
		return llvm.ConstInt(b.uintptrType, uint64(align), false), nil
	case "Offsetof": // unsafe.Offsetof
		// This builtin is a bit harder to implement and may need a bit of
		// refactoring to work (it may be easier to implement if we have access
		// to the underlying Go SSA instruction). It is also rarely used: it
		// only applies in generic code and unsafe.Offsetof isn't very commonly
		// used anyway.
		// In other words, postpone it to some other day.
		return llvm.Value{}, b.makeError(pos, "todo: unsafe.Offsetof")
	case "Sizeof": // unsafe.Sizeof
		size := b.targetData.TypeAllocSize(argValues[0].Type())
		return llvm.ConstInt(b.uintptrType, size, false), nil
	case "Slice", "String": // unsafe.Slice, unsafe.String
		// This creates a slice or string from a pointer and a length.
		// Note that the exception mentioned in the documentation (if the
		// pointer and length are nil, the slice is also nil) is trivially
		// already the case.
		ptr := argValues[0]
		len := argValues[1]
		var elementType llvm.Type
		if callName == "Slice" {
			elementType = b.getLLVMType(argTypes[0].Underlying().(*types.Pointer).Elem())
		} else {
			elementType = b.i8
		}
		b.createUnsafeSliceStringCheck("unsafe."+callName, ptr, len, elementType, argTypes[1].Underlying().(*types.Basic))
		len = b.createZExtOrTrunc(len, b.uintptrType)
		if callName == "Slice" {
			slice := llvm.Undef(b.ctx.StructType([]llvm.Type{
				ptr.Type(),
				b.uintptrType,
				b.uintptrType,
			}, false))
			slice = b.CreateInsertValue(slice, ptr, 0, "")
			slice = b.CreateInsertValue(slice, len, 1, "")
			slice = b.CreateInsertValue(slice, len, 2, "")
			return slice, nil
		} else {
			str := llvm.Undef(b.getLLVMRuntimeType("_string"))
			str = b.CreateInsertValue(str, argValues[0], 0, "")
			str = b.CreateInsertValue(str, len, 1, "")
			return str, nil
		}
	case "SliceData", "StringData": // unsafe.SliceData, unsafe.StringData
		return b.CreateExtractValue(argValues[0], 0, "slice.data"), nil
	default:
		return llvm.Value{}, b.makeError(pos, "todo: builtin: "+callName)
	}
}

// createSliceClear zeroes all elements of the given slice value, like the
// clear builtin does for slices.
func (b *builder) createSliceClear(value llvm.Value, elemType types.Type) {
	elementType := b.getLLVMType(elemType)
	elementSize := b.targetData.TypeAllocSize(elementType)
	elementAlign := b.targetData.ABITypeAlignment(elementType)

	// The pointer to the data to be cleared.
	llvmBuf := b.CreateExtractValue(value, 0, "buf")

	// The length (in bytes) to be cleared.
	llvmLen := b.CreateExtractValue(value, 1, "len")
	llvmLen = b.CreateMul(llvmLen, llvm.ConstInt(llvmLen.Type(), elementSize, false), "")

	// Do the clear operation using the LLVM memset builtin.
	// This is also correct for nil slices: in those cases, len will be
	// 0 which means the memset call is a no-op (according to the LLVM
	// LangRef).
	memset := b.getMemsetFunc()
	call := b.createCall(memset.GlobalValueType(), memset, []llvm.Value{
		llvmBuf,                       // dest
		llvm.ConstInt(b.i8, 0, false), // val
		llvmLen,                       // len
		b.i1False,                     // isVolatile
	}, "")
	call.AddCallSiteAttribute(1, b.ctx.CreateEnumAttribute(llvm.AttributeKindID("align"), uint64(elementAlign)))
}

// createFunctionCall lowers a Go SSA call instruction (to a simple function,
// closure, function pointer, builtin, method, etc.) to LLVM IR, usually a call
// instruction.
//
// This is also where compiler intrinsics are implemented.
func (b *builder) createFunctionCall(instr *ssa.CallCommon) (llvm.Value, error) {
	b.markRuntimeFeatureUse(instr)

	// See if this is an intrinsic function that is handled specially.
	if fn := instr.StaticCallee(); fn != nil {
		// Direct function call, either to a named or anonymous (directly
		// applied) function call. If it is anonymous, it may be a closure.
		name := b.getFunctionInfo(fn).linkName
		switch {
		case name == "device.Asm" || name == "device/arm.Asm" || name == "device/arm64.Asm" || name == "device/avr.Asm" || name == "device/riscv.Asm":
			return b.createInlineAsm(instr.Args)
		case isInlineAsmFull(name):
			return b.createInlineAsmFull(instr)
		case strings.HasPrefix(name, "device/arm.SVCall"):
			return b.emitSVCall(instr.Args, getPos(instr), "r", 3)
		case armEventInstructions[name] != "":
			return b.emitARMEvent(armEventInstructions[name]), nil
		case strings.HasPrefix(name, "device/arm64.SVCall"):
			return b.emitSVCall(instr.Args, getPos(instr), "x", 7)
		case strings.HasPrefix(name, "(device/riscv.CSR)."):
			return b.emitCSROperation(instr)
		case strings.HasPrefix(name, "runtime/volatile.") || strings.HasPrefix(name, "(*runtime/volatile."):
			if val, ok, err := b.createVolatileCall(instr, name); ok {
				return val, err
			}
		case strings.HasPrefix(name, "syscall.rawSyscallNoError") || strings.HasPrefix(name, "golang.org/x/sys/unix.RawSyscallNoError"):
			// Must come before the RawSyscall prefix match below.
			return b.createRawSyscallNoError(instr)
		case (strings.HasPrefix(name, "syscall.Syscall") || strings.HasPrefix(name, "syscall.RawSyscall") || strings.HasPrefix(name, "golang.org/x/sys/unix.Syscall") || strings.HasPrefix(name, "golang.org/x/sys/unix.RawSyscall")) && name != "syscall.SyscallN":
			return b.createSyscall(instr)
		case name == "syscall.syscalln":
			if b.GOOS == "windows" {
				return b.createSyscalln(instr)
			}
		case name == "runtime.supportsRecover":
			if b.supportsRecover() {
				return b.i1True, nil
			} else {
				return b.i1False, nil
			}
		case name == "runtime.panicStrategy":
			panicStrategy := map[string]uint64{
				"print": tinygo.PanicStrategyPrint,
				"trap":  tinygo.PanicStrategyTrap,
			}[b.Config.PanicStrategy]
			return llvm.ConstInt(b.i8, panicStrategy, false), nil
		case name == "runtime/interrupt.New":
			return b.createInterruptGlobal(instr)
		case name == "runtime.exportedFuncPtr":
			_, ptr := b.getFunction(instr.Args[0].(*ssa.Function))
			return b.CreatePtrToInt(ptr, b.uintptrType, ""), nil
		case name == "internal/abi.DecomposeInterface":
			return b.createDecomposeInterface(instr)
		case name == "internal/abi.FuncPCABI0":
			retval := b.createDarwinFuncPCABI0Call(instr)
			if !retval.IsNil() {
				return retval, nil
			}
		}
	}

	// Try to call the function directly for trivially static calls.
	var callee, context llvm.Value
	var calleeType llvm.Type
	var invokeTypecode, invokeReceiver llvm.Value
	exported := false
	if fn := instr.StaticCallee(); fn != nil {
		calleeType, callee = b.getFunction(fn)
		info := b.getFunctionInfo(fn)
		if callee.IsNil() {
			return llvm.Value{}, b.makeError(instr.Pos(), "undefined function: "+info.linkName)
		}
		switch value := instr.Value.(type) {
		case *ssa.Function:
			// Regular function call. No context is necessary.
			context = b.dataPtrUndef
			if info.isVariadic() && len(fn.Params) == 0 {
				// This matches Clang, see: https://godbolt.org/z/Gqv49xKMq
				// Eventually we might be able to eliminate this special case
				// entirely. For details, see:
				// https://discourse.llvm.org/t/rfc-enabling-wstrict-prototypes-by-default-in-c/60521
				calleeType = llvm.FunctionType(callee.GlobalValueType().ReturnType(), nil, false)
			}
		case *ssa.MakeClosure:
			// A call on a func value, but the callee is trivial to find. For
			// example: immediately applied functions.
			funcValue := b.getValue(value, getPos(value))
			context = b.extractFuncContext(funcValue)
		default:
			panic("StaticCallee returned an unexpected value")
		}
		exported = info.isExported()
	} else if call, ok := instr.Value.(*ssa.Builtin); ok {
		// Builtin function (append, close, delete, etc.).)
		var params []llvm.Value
		var argTypes []types.Type
		for _, arg := range instr.Args {
			argTypes = append(argTypes, arg.Type())
			params = append(params, b.getValue(arg, getPos(instr)))
		}
		return b.createBuiltin(argTypes, params, call.Name(), instr.Pos())
	} else if instr.IsInvoke() {
		// Interface method call (aka invoke call).
		itf := b.getValue(instr.Value, getPos(instr)) // interface value (runtime._interface)
		invokeTypecode = b.CreateExtractValue(itf, 0, "invoke.func.typecode")
		invokeReceiver = b.CreateExtractValue(itf, 1, "invoke.func.value")
		callee = b.getInvokeFunction(instr)
		calleeType = callee.GlobalValueType()
		context = b.dataPtrUndef
	} else {
		// Function pointer.
		value := b.getValue(instr.Value, getPos(instr))
		// This is a func value, which cannot be called directly. We have to
		// extract the function pointer and context first from the func value.
		callee, context = b.decodeFuncValue(value)
		calleeType = b.getLLVMFunctionType(instr.Value.Type().Underlying().(*types.Signature))
		b.createNilCheck(instr.Value, callee, "fpcall")
	}

	abi := b.getFunctionABI(instr.Signature(), exported)
	paramOffset := 0
	if instr.IsInvoke() {
		abi = b.getInterfaceFunctionABI(instr.Signature())
		paramOffset = 1
	}
	params := b.getCallArguments(instr.Args, abi.params[paramOffset:])
	if instr.IsInvoke() {
		params = append([]llvm.Value{invokeReceiver}, params...)
		params = append(params, invokeTypecode)
	}

	if !exported {
		if abi.indirectResult {
			result := b.createIndirectStorage(abi.resultType, "call.result")
			params = append([]llvm.Value{result}, params...)
			params = append(params, context)
			b.createInvoke(calleeType, callee, params, "", instr)
			return result, nil
		}
		// This function takes a context parameter.
		// Add it to the end of the parameter list.
		params = append(params, context)
	} else if b.isIndirectAggregate(abi.resultType) {
		// The export ABI returns large values directly. Storing the result
		// right away means one GC root covers all of its pointers.
		result := b.createIndirectStorage(abi.resultType, "call.result")
		b.CreateStore(b.createInvoke(calleeType, callee, params, "", instr), result)
		return result, nil
	}

	call := b.createInvoke(calleeType, callee, params, "", instr)
	if b.SpeedLevel > 0 {
		if plan, _, ok := b.planRangeFunc(instr); ok {
			b.inlineRangeFunc(call, callee, instr, plan)
		}
	}
	return call, nil
}

// getValue returns the LLVM value of a constant, function value, global, or
// already processed SSA expression.
func (b *builder) getValue(expr ssa.Value, pos token.Pos) llvm.Value {
	switch expr := expr.(type) {
	case *ssa.Const:
		if pos == token.NoPos {
			// If the position isn't known, at least try to find in which file
			// it is defined.
			file := b.program.Fset.File(b.fn.Pos())
			if file != nil {
				pos = file.Pos(0)
			}
		}
		return b.createConst(expr, pos)
	case *ssa.Function:
		var fn llvm.Value
		if b.getFunctionInfo(expr).isExported() {
			// Imports (//go:wasmimport) are wrapped in a Go ABI function.
			// Other exported functions use a different ABI.
			if expr.Blocks == nil {
				fn = b.getImportFuncValueWrapper(expr)
			}
			if fn.IsNil() {
				b.addError(expr.Pos(), "cannot use an exported function as value: "+expr.String())
				return llvm.Undef(b.getLLVMType(expr.Type()))
			}
		} else {
			_, fn = b.getFunction(expr)
		}
		b.markReflectFunctionValue(expr, fn)
		return b.createFuncValue(fn, b.dataPtrNull, expr.Signature)
	case *ssa.Global:
		value := b.getGlobal(expr)
		if value.IsNil() {
			b.addError(expr.Pos(), "global not found: "+expr.RelString(nil))
			return llvm.Undef(b.getLLVMType(expr.Type()))
		}
		return value
	default:
		// other (local) SSA value
		if ptr, ok := b.indirectValues[expr]; ok {
			if b.NeedsStackObjects {
				// Rooting the storage past the instruction roots every loaded pointer.
				b.keepAlive = append(b.keepAlive, ptr)
			}
			return b.CreateLoad(b.getLLVMType(expr.Type()), ptr, "")
		}
		if value, ok := b.locals[expr]; ok {
			return value
		} else {
			// indicates a compiler bug
			panic("SSA value not previously found in function: " + expr.String())
		}
	}
}

// maxSliceSize determines the maximum size a slice of the given element type
// can be.
func (c *context) maxSliceSize(elementType llvm.Type) uint64 {
	return c.maxLen / max(c.targetData.TypeAllocSize(elementType), 1)
}

// goHeapAddressBits matches heapAddrBits for Go's common 64-bit targets.
// See https://github.com/golang/go/blob/2ff5743d9fd52fac166225e75df0c2c1edf82abb/src/runtime/malloc.go#L207-L220.
const goHeapAddressBits = 48

// maxSliceAllocationSize determines the maximum length of an allocated slice.
func (c *context) maxSliceAllocationSize(elementType llvm.Type) uint64 {
	return c.maxAllocationElements(c.maxSliceSize(elementType), c.targetData.TypeAllocSize(elementType))
}

// maxAllocationElements limits maxElements to the maxAlloc limit of Go on
// 64-bit targets. Zero-size elements have no limit.
func (c *context) maxAllocationElements(maxElements, elementSize uint64) uint64 {
	if c.ptrBits <= goHeapAddressBits || elementSize == 0 {
		return maxElements
	}
	return min(maxElements, (uint64(1)<<goHeapAddressBits)/elementSize)
}

// makeSliceCheckIsRedundant returns whether the bounds check for a make
// can never fail, because len <= cap and cap fits in an allocation.
func (b *builder) makeSliceCheckIsRedundant(expr *ssa.MakeSlice, elemType llvm.Type, maxAllocationSize uint64) bool {
	if lc, ok := expr.Len.(*ssa.Const); ok && lc.Value != nil {
		if cc, ok := expr.Cap.(*ssa.Const); ok && cc.Value != nil {
			l, lok := constant.Uint64Val(constant.ToInt(lc.Value))
			c, cok := constant.Uint64Val(constant.ToInt(cc.Value))
			return lok && cok && l <= c && c <= maxAllocationSize
		}
		l, lok := constant.Uint64Val(constant.ToInt(lc.Value))
		if !lok || l != 0 {
			return false
		}
	} else if !sameLenOrCap(expr.Len, expr.Cap) {
		return false
	}
	return b.capFitsAllocation(expr.Cap, elemType, maxAllocationSize)
}

// sameLenOrCap returns whether a and b are the same value or equal
// len/cap calls on the same operand.
func sameLenOrCap(a, b ssa.Value) bool {
	if a == b {
		return true
	}
	ca, ok1 := a.(*ssa.Call)
	cb, ok2 := b.(*ssa.Call)
	if !ok1 || !ok2 {
		return false
	}
	ba, ok1 := ca.Call.Value.(*ssa.Builtin)
	bb, ok2 := cb.Call.Value.(*ssa.Builtin)
	if !ok1 || !ok2 || ba.Name() != bb.Name() || (ba.Name() != "len" && ba.Name() != "cap") {
		return false
	}
	return ca.Call.Args[0] == cb.Call.Args[0]
}

// capFitsAllocation returns whether v is known to be between 0 and
// maxAllocationSize.
func (b *builder) capFitsAllocation(v ssa.Value, elemType llvm.Type, maxAllocationSize uint64) bool {
	if basic, ok := v.Type().Underlying().(*types.Basic); ok && basic.Info()&types.IsUnsigned != 0 {
		bits := b.getLLVMType(v.Type()).IntTypeWidth()
		if bits < 64 && (uint64(1)<<bits)-1 <= maxAllocationSize {
			return true
		}
	}

	if maxAllocationSize != b.maxSliceSize(elemType) {
		return false
	}
	call, ok := v.(*ssa.Call)
	if !ok {
		return false
	}
	builtin, ok := call.Call.Value.(*ssa.Builtin)
	if !ok || (builtin.Name() != "len" && builtin.Name() != "cap") {
		return false
	}
	var srcElem types.Type
	switch arg := call.Call.Args[0].Type().Underlying().(type) {
	case *types.Basic: // string
		if arg.Info()&types.IsString == 0 || builtin.Name() != "len" {
			return false
		}
		srcElem = types.Typ[types.Byte]
	case *types.Slice:
		srcElem = arg.Elem()
	case *types.Array:
		srcElem = arg.Elem()
	case *types.Pointer:
		array, ok := arg.Elem().Underlying().(*types.Array)
		if !ok {
			return false
		}
		srcElem = array.Elem()
	default:
		return false
	}
	srcSize := b.targetData.TypeAllocSize(b.getLLVMType(srcElem))
	dstSize := b.targetData.TypeAllocSize(elemType)
	return srcSize >= dstSize && srcSize > 0
}

// createExpr translates a Go SSA expression to LLVM IR. This can be zero, one,
// or multiple LLVM IR instructions and/or runtime calls.
func (b *builder) createExpr(expr ssa.Value) (llvm.Value, error) {
	if _, ok := b.locals[expr]; ok {
		// sanity check
		panic("instruction has already been created: " + expr.String())
	}

	switch expr := expr.(type) {
	case *ssa.Alloc:
		if b.capturedStore(expr) != nil {
			// Captured by value, nothing to allocate. See capture.go.
			return llvm.ConstNull(b.dataPtrType), nil
		}
		typ := b.getLLVMType(expr.Type().Underlying().(*types.Pointer).Elem())
		size := b.targetData.TypeAllocSize(typ)
		// Move all "large" allocations to the heap.
		if expr.Heap || size > b.MaxStackAlloc {
			// Calculate ^uintptr(0)
			maxSize := (uint64(1) << b.ptrBits) - 1
			if size > maxSize {
				// Size would be truncated if truncated to uintptr.
				return llvm.Value{}, b.makeError(expr.Pos(), fmt.Sprintf("value is too big (%v bytes)", size))
			}
			sizeValue := llvm.ConstInt(b.uintptrType, size, false)
			layoutValue := b.createObjectLayout(typ, expr.Pos())
			align := b.targetData.ABITypeAlignment(typ)
			buf := b.createAlloc(sizeValue, layoutValue, align, expr.Comment)
			return buf, nil
		} else {
			buf := llvmutil.CreateEntryBlockAlloca(b.Builder, typ, expr.Comment)
			if b.targetData.TypeAllocSize(typ) != 0 {
				b.CreateStore(llvm.ConstNull(typ), buf) // zero-initialize var
			}
			return buf, nil
		}
	case *ssa.BinOp:
		if isUntypedNil(expr.X) && isUntypedNil(expr.Y) {
			// go/ssa gives a constant nil compared against nil the type untyped nil.
			if expr.Op == token.EQL {
				return b.i1True, nil
			}
			return b.i1False, nil
		}
		if b.isMemComparison(expr) {
			innerType := expr.X.Type()
			pattern := b.memCmpPattern(innerType)
			align := b.targetData.ABITypeAlignment(b.getLLVMType(innerType))
			xZero := isZeroConst(expr.X)
			yZero := isZeroConst(expr.Y)
			var result llvm.Value
			switch {
			case xZero && yZero:
				result = b.i1True
			case yZero:
				x := b.getValuePointer(expr.X)
				result = b.memIsZeroWithPattern(b.Builder, pattern, x, uint64(align), "")
			case xZero:
				y := b.getValuePointer(expr.Y)
				result = b.memIsZeroWithPattern(b.Builder, pattern, y, uint64(align), "")
			default:
				x := b.getValuePointer(expr.X)
				y := b.getValuePointer(expr.Y)
				result = b.memCmpWithPattern(pattern, x, y, uint64(align), "")
			}
			if expr.Op == token.NEQ {
				result = b.CreateNot(result, "")
			}
			return result, nil
		}
		if isStringConcat(expr) && b.fuseStringConcat() {
			if parts := b.stringConcatParts(expr, nil); len(parts) > 2 {
				return b.createStringConcatN(expr, parts), nil
			}
		}
		x := b.getValue(expr.X, getPos(expr))
		y := b.getValue(expr.Y, getPos(expr))
		if isRangeLoopCompare(expr) {
			// An unsigned compare gives the same result here. It matches the
			// unsigned bounds check of the element, which LLVM then removes.
			return b.CreateICmp(llvm.IntULT, x, y, ""), nil
		}
		return b.createBinOp(expr.Op, expr.X.Type(), expr.Y.Type(), x, y, expr.Pos())
	case *ssa.Call:
		return b.createFunctionCall(expr.Common())
	case *ssa.ChangeInterface:
		// Do not change between interface types: always use the underlying
		// (concrete) type in the type number of the interface. Every method
		// call on an interface will do a lookup which method to call.
		// This is different from how the official Go compiler works, because of
		// heap allocation and because it's easier to implement, see:
		// https://research.swtch.com/interfaces
		return b.getValue(expr.X, getPos(expr)), nil
	case *ssa.ChangeType:
		// This instruction changes the type, but the underlying value remains
		// the same. This is often a no-op, but sometimes we have to change the
		// LLVM type as well.
		llvmType := b.getLLVMType(expr.Type())
		if b.isIndirectAggregate(llvmType) {
			sourceType := b.getLLVMType(expr.X.Type())
			if !b.isIndirectAggregate(sourceType) || b.targetData.TypeAllocSize(sourceType) != b.targetData.TypeAllocSize(llvmType) {
				return llvm.Value{}, errors.New("todo: indirect aggregate ChangeType with different layout")
			}
			return b.getValuePointer(expr.X), nil
		}
		x := b.getValue(expr.X, getPos(expr))
		if x.Type() == llvmType {
			// Different Go type but same LLVM type (for example, named int).
			// This is the common case.
			return x, nil
		}
		// Figure out what kind of type we need to cast.
		switch llvmType.TypeKind() {
		case llvm.StructTypeKind:
			// Unfortunately, we can't just bitcast structs. We have to
			// actually create a new struct of the correct type and insert the
			// values from the previous struct in there.
			value := llvm.Undef(llvmType)
			for i := 0; i < llvmType.StructElementTypesCount(); i++ {
				field := b.CreateExtractValue(x, i, "changetype.field")
				value = b.CreateInsertValue(value, field, i, "changetype.struct")
			}
			return value, nil
		default:
			return llvm.Value{}, errors.New("todo: unknown ChangeType type: " + expr.X.Type().String())
		}
	case *ssa.Const:
		panic("const is not an expression")
	case *ssa.Convert:
		x := b.getValue(expr.X, getPos(expr))
		if isByteSliceToStringComparison(expr) {
			str := llvm.Undef(b.getLLVMRuntimeType("_string"))
			str = b.CreateInsertValue(str, b.CreateExtractValue(x, 0, ""), 0, "")
			str = b.CreateInsertValue(str, b.CreateExtractValue(x, 1, ""), 1, "")
			return str, nil
		}
		return b.createConvert(expr.X.Type(), expr.Type(), x, expr.Pos())
	case *ssa.Extract:
		if _, ok := expr.Tuple.(*ssa.Select); ok {
			return b.getChanSelectResult(expr), nil
		}
		if next, ok := expr.Tuple.(*ssa.Next); ok {
			if buf, ok := b.mapNextBuf[next]; ok {
				fieldPtr := b.CreateStructGEP(buf.typ, buf.ptr, expr.Index, "")
				return b.loadFromStorage(fieldPtr, expr.Type(), expr.Name()), nil
			}
		}
		if value := b.getValueField(expr.Tuple, expr.Index, expr.Type(), expr.Name()); !value.IsNil() {
			return value, nil
		}
		value := b.getValue(expr.Tuple, getPos(expr))
		return b.CreateExtractValue(value, expr.Index, ""), nil
	case *ssa.Field:
		if value := b.getValueField(expr.X, expr.Field, expr.Type(), expr.Name()); !value.IsNil() {
			return value, nil
		}
		value := b.getValue(expr.X, getPos(expr))
		result := b.CreateExtractValue(value, expr.Field, "")
		return result, nil
	case *ssa.FieldAddr:
		val := b.getValue(expr.X, getPos(expr))
		// Check for nil pointer before calculating the address, from the spec:
		// > For an operand x of type T, the address operation &x generates a
		// > pointer of type *T to x. [...] If the evaluation of x would cause a
		// > run-time panic, then the evaluation of &x does too.
		b.createNilCheck(expr.X, val, "gep")
		// Do a GEP on the pointer to get the field address.
		indices := []llvm.Value{
			llvm.ConstInt(b.i32, 0, false),
			llvm.ConstInt(b.i32, uint64(expr.Field), false),
		}
		elementType := b.getLLVMType(expr.X.Type().Underlying().(*types.Pointer).Elem())
		return b.CreateInBoundsGEP(elementType, val, indices, ""), nil
	case *ssa.Function:
		panic("function is not an expression")
	case *ssa.Global:
		panic("global is not an expression")
	case *ssa.Index:
		index := b.getValue(expr.Index, getPos(expr))

		switch xType := expr.X.Type().Underlying().(type) {
		case *types.Basic: // extract byte from string
			collection := b.getValue(expr.X, getPos(expr))
			// Value type must be a string, which is a basic type.
			if xType.Info()&types.IsString == 0 {
				panic("lookup on non-string?")
			}

			// Sometimes, the index can be e.g. an uint8 or int8, and we have to
			// correctly extend that type for two reasons:
			//  1. The lookup bounds check expects an index of at least uintptr
			//     size.
			//  2. getelementptr has signed operands, and therefore s[uint8(x)]
			//     can be lowered as s[int8(x)]. That would be a bug.
			index = b.extendInteger(index, expr.Index.Type(), b.uintptrType)

			// Bounds check.
			length := b.CreateExtractValue(collection, 1, "len")
			b.createLookupBoundsCheck(length, index)

			// Lookup byte
			buf := b.CreateExtractValue(collection, 0, "")
			bufPtr := b.CreateInBoundsGEP(b.i8, buf, []llvm.Value{index}, "")
			return b.CreateLoad(b.i8, bufPtr, ""), nil
		case *types.Array: // extract element from array
			// Extend index to at least uintptr size, because getelementptr
			// assumes index is a signed integer.
			index = b.extendInteger(index, expr.Index.Type(), b.uintptrType)

			// Check bounds.
			arrayLen := llvm.ConstInt(b.uintptrType, uint64(xType.Len()), false)
			b.createLookupBoundsCheck(arrayLen, index)

			// Can't load directly from array (as index is non-constant), so
			// have to do it using an alloca+gep+load.
			arrayType := b.getLLVMType(expr.X.Type())
			storage := b.getValueStorage(expr.X, "index.alloca")
			zero := llvm.ConstInt(b.i32, 0, false)
			ptr := b.CreateInBoundsGEP(arrayType, storage.ptr, []llvm.Value{zero, index}, "index.gep")
			result := b.loadFromStorage(ptr, expr.Type(), "index.load")
			b.endValueStorage(storage)
			return result, nil
		default:
			panic("unknown *ssa.Index type")
		}
	case *ssa.IndexAddr:
		val := b.getValue(expr.X, getPos(expr))
		index := b.getValue(expr.Index, getPos(expr))

		// Get buffer pointer and length
		var bufptr, buflen llvm.Value
		var bufType llvm.Type
		switch ptrTyp := expr.X.Type().Underlying().(type) {
		case *types.Pointer:
			typ := ptrTyp.Elem().Underlying()
			switch typ := typ.(type) {
			case *types.Array:
				bufptr = val
				buflen = llvm.ConstInt(b.uintptrType, uint64(typ.Len()), false)
				bufType = b.getLLVMType(typ)
				// Check for nil pointer before calculating the address, from
				// the spec:
				// > For an operand x of type T, the address operation &x
				// > generates a pointer of type *T to x. [...] If the
				// > evaluation of x would cause a run-time panic, then the
				// > evaluation of &x does too.
				b.createNilCheck(expr.X, bufptr, "gep")
			default:
				return llvm.Value{}, b.makeError(expr.Pos(), "todo: indexaddr: "+typ.String())
			}
		case *types.Slice:
			bufptr = b.CreateExtractValue(val, 0, "indexaddr.ptr")
			buflen = b.CreateExtractValue(val, 1, "indexaddr.len")
			bufType = b.getLLVMType(ptrTyp.Elem())
		default:
			return llvm.Value{}, b.makeError(expr.Pos(), "todo: indexaddr: "+ptrTyp.String())
		}

		// Make sure index is at least the size of uintptr because getelementptr
		// assumes index is a signed integer.
		index = b.extendInteger(index, expr.Index.Type(), b.uintptrType)

		// Bounds check.
		b.createLookupBoundsCheck(buflen, index)

		switch expr.X.Type().Underlying().(type) {
		case *types.Pointer:
			indices := []llvm.Value{
				llvm.ConstInt(b.i32, 0, false),
				index,
			}
			return b.CreateInBoundsGEP(bufType, bufptr, indices, ""), nil
		case *types.Slice:
			return b.CreateInBoundsGEP(bufType, bufptr, []llvm.Value{index}, ""), nil
		default:
			panic("unreachable")
		}
	case *ssa.Lookup: // map lookup
		value := b.getValue(expr.X, getPos(expr))
		valueType := expr.Type()
		if expr.CommaOk {
			valueType = valueType.(*types.Tuple).At(0).Type()
		}
		return b.createMapLookup(expr.X.Type().Underlying().(*types.Map).Key(), valueType, value, expr.Index, expr.CommaOk, expr.Pos())
	case *ssa.MakeChan:
		return b.createMakeChan(expr), nil
	case *ssa.MakeClosure:
		return b.parseMakeClosure(expr)
	case *ssa.MakeInterface:
		if b.isOversizedAggregate(expr.X.Type()) {
			typ := b.getLLVMType(expr.X.Type())
			ptr := b.copyToIndirectStorage(b.getValuePointer(expr.X), typ, "interface.value")
			return b.createMakeInterfaceFromPointer(ptr, expr.X.Type()), nil
		}
		val := b.getValue(expr.X, getPos(expr))
		return b.createMakeInterface(val, expr.X.Type(), expr.Pos()), nil
	case *ssa.MakeMap:
		return b.createMakeMap(expr)
	case *ssa.MakeSlice:
		sliceLen := b.getValue(expr.Len, getPos(expr))
		sliceCap := b.getValue(expr.Cap, getPos(expr))
		sliceType := expr.Type().Underlying().(*types.Slice)
		llvmElemType := b.getLLVMType(sliceType.Elem())
		elemSize := b.targetData.TypeAllocSize(llvmElemType)
		elemAlign := b.targetData.ABITypeAlignment(llvmElemType)
		elemSizeValue := llvm.ConstInt(b.uintptrType, elemSize, false)

		maxSize := b.maxSliceSize(llvmElemType)
		if maxSize == 0 {
			// This seems to be checked by the typechecker already, but let's
			// check it again just to be sure.
			return llvm.Value{}, b.makeError(expr.Pos(), fmt.Sprintf("slice element type is too big (%v bytes)", elemSize))
		}

		// Bounds checking.
		lenType := expr.Len.Type().Underlying().(*types.Basic)
		capType := expr.Cap.Type().Underlying().(*types.Basic)
		maxAllocationSize := b.maxSliceAllocationSize(llvmElemType)
		maxSizeValue := llvm.ConstInt(b.uintptrType, maxAllocationSize, false)
		if !b.makeSliceCheckIsRedundant(expr, llvmElemType, maxAllocationSize) {
			b.createSliceBoundsCheck(maxSizeValue, sliceLen, sliceCap, sliceCap, lenType, capType, capType, false)
		}

		// Allocate the backing array.
		sliceCapCast, err := b.createConvert(expr.Cap.Type(), types.Typ[types.Uintptr], sliceCap, expr.Pos())
		if err != nil {
			return llvm.Value{}, err
		}
		sliceSize := b.CreateBinOp(llvm.Mul, elemSizeValue, sliceCapCast, "makeslice.cap")
		layoutValue := b.createObjectLayout(llvmElemType, expr.Pos())
		slicePtr := b.createAlloc(sliceSize, layoutValue, elemAlign, "makeslice.buf")

		// Extend or truncate if necessary. This is safe as we've already done
		// the bounds check.
		sliceLen, err = b.createConvert(expr.Len.Type(), types.Typ[types.Uintptr], sliceLen, expr.Pos())
		if err != nil {
			return llvm.Value{}, err
		}
		sliceCap, err = b.createConvert(expr.Cap.Type(), types.Typ[types.Uintptr], sliceCap, expr.Pos())
		if err != nil {
			return llvm.Value{}, err
		}

		// Create the slice.
		slice := llvm.Undef(b.getLLVMType(expr.Type()))
		slice = b.CreateInsertValue(slice, slicePtr, 0, "")
		slice = b.CreateInsertValue(slice, sliceLen, 1, "")
		slice = b.CreateInsertValue(slice, sliceCap, 2, "")
		return slice, nil
	case *ssa.Next:
		rangeVal := expr.Iter.(*ssa.Range).X
		llvmRangeVal := b.getValue(rangeVal, getPos(expr))
		it := b.getValue(expr.Iter, getPos(expr))
		if expr.IsString {
			return b.createRuntimeCall("stringNext", []llvm.Value{llvmRangeVal, it}, "range.next"), nil
		} else { // map
			return b.createMapIteratorNext(expr, rangeVal, llvmRangeVal, it), nil
		}
	case *ssa.Phi:
		phiType := b.storedParamType(b.getLLVMType(expr.Type()))
		phi := b.CreatePHI(phiType, "")
		b.phis = append(b.phis, phiNode{expr, phi})
		return phi, nil
	case *ssa.Range:
		var iteratorType llvm.Type
		switch typ := expr.X.Type().Underlying().(type) {
		case *types.Basic: // string
			iteratorType = b.getLLVMRuntimeType("stringIterator")
		case *types.Map:
			iteratorType = b.getLLVMRuntimeType("hashmapIterator")
		default:
			panic("unknown type in range: " + typ.String())
		}
		it, _ := b.createTemporaryAlloca(iteratorType, "range.it")
		b.CreateStore(llvm.ConstNull(iteratorType), it)
		return it, nil
	case *ssa.Select:
		return b.createSelect(expr), nil
	case *ssa.Slice:
		value := b.getValue(expr.X, getPos(expr))

		var lowType, highType, maxType *types.Basic
		var low, high, max llvm.Value

		if expr.Low != nil {
			lowType = expr.Low.Type().Underlying().(*types.Basic)
			low = b.getValue(expr.Low, getPos(expr))
			low = b.extendInteger(low, lowType, b.uintptrType)
		} else {
			lowType = types.Typ[types.Uintptr]
			low = b.uintptrZero
		}

		if expr.High != nil {
			highType = expr.High.Type().Underlying().(*types.Basic)
			high = b.getValue(expr.High, getPos(expr))
			high = b.extendInteger(high, highType, b.uintptrType)
		} else {
			highType = types.Typ[types.Uintptr]
		}

		if expr.Max != nil {
			maxType = expr.Max.Type().Underlying().(*types.Basic)
			max = b.getValue(expr.Max, getPos(expr))
			max = b.extendInteger(max, maxType, b.uintptrType)
		} else {
			maxType = types.Typ[types.Uintptr]
		}

		switch typ := expr.X.Type().Underlying().(type) {
		case *types.Pointer: // pointer to array
			// slice an array
			arrayType := typ.Elem().Underlying().(*types.Array)
			length := arrayType.Len()
			llvmLen := llvm.ConstInt(b.uintptrType, uint64(length), false)
			if high.IsNil() {
				high = llvmLen
			}
			if max.IsNil() {
				max = llvmLen
			}
			indices := []llvm.Value{
				llvm.ConstInt(b.i32, 0, false),
				low,
			}

			b.createNilCheck(expr.X, value, "slice")
			b.createSliceBoundsCheck(llvmLen, low, high, max, lowType, highType, maxType, false)

			// Truncate ints bigger than uintptr. This is after the bounds
			// check so it's safe.
			if low.Type().IntTypeWidth() > b.ptrBits {
				low = b.CreateTrunc(low, b.uintptrType, "")
			}
			if high.Type().IntTypeWidth() > b.ptrBits {
				high = b.CreateTrunc(high, b.uintptrType, "")
			}
			if max.Type().IntTypeWidth() > b.ptrBits {
				max = b.CreateTrunc(max, b.uintptrType, "")
			}

			sliceLen := b.CreateSub(high, low, "slice.len")
			slicePtr := b.CreateInBoundsGEP(b.getLLVMType(arrayType), value, indices, "slice.ptr")
			sliceCap := b.CreateSub(max, low, "slice.cap")

			slice := llvm.Undef(b.getLLVMType(expr.Type()))
			slice = b.CreateInsertValue(slice, slicePtr, 0, "")
			slice = b.CreateInsertValue(slice, sliceLen, 1, "")
			slice = b.CreateInsertValue(slice, sliceCap, 2, "")
			return slice, nil

		case *types.Slice:
			// slice a slice
			oldPtr := b.CreateExtractValue(value, 0, "")
			oldLen := b.CreateExtractValue(value, 1, "")
			oldCap := b.CreateExtractValue(value, 2, "")
			if (expr.High != nil || expr.Max != nil) && lenIsUsed(expr.X) {
				b.createLenCapAssume(oldLen, oldCap)
			}
			if high.IsNil() {
				high = oldLen
			}
			if max.IsNil() {
				max = oldCap
			}

			b.createSliceBoundsCheck(oldCap, low, high, max, lowType, highType, maxType, expr.High == nil && expr.Max == nil)

			// Truncate ints bigger than uintptr. This is after the bounds
			// check so it's safe.
			if low.Type().IntTypeWidth() > b.ptrBits {
				low = b.CreateTrunc(low, b.uintptrType, "")
			}
			if high.Type().IntTypeWidth() > b.ptrBits {
				high = b.CreateTrunc(high, b.uintptrType, "")
			}
			if max.Type().IntTypeWidth() > b.ptrBits {
				max = b.CreateTrunc(max, b.uintptrType, "")
			}

			ptrElemType := b.getLLVMType(typ.Elem())
			newPtr := b.CreateInBoundsGEP(ptrElemType, oldPtr, []llvm.Value{low}, "")
			newLen := b.CreateSub(high, low, "")
			newCap := b.CreateSub(max, low, "")
			slice := llvm.Undef(b.getLLVMType(expr.Type()))
			slice = b.CreateInsertValue(slice, newPtr, 0, "")
			slice = b.CreateInsertValue(slice, newLen, 1, "")
			slice = b.CreateInsertValue(slice, newCap, 2, "")
			return slice, nil

		case *types.Basic:
			if typ.Info()&types.IsString == 0 {
				return llvm.Value{}, b.makeError(expr.Pos(), "unknown slice type: "+typ.String())
			}
			// slice a string
			if expr.Max != nil {
				// This might as well be a panic, as the frontend should have
				// handled this already.
				return llvm.Value{}, b.makeError(expr.Pos(), "slicing a string with a max parameter is not allowed by the spec")
			}
			oldPtr := b.CreateExtractValue(value, 0, "")
			oldLen := b.CreateExtractValue(value, 1, "")
			if high.IsNil() {
				high = oldLen
			}

			b.createSliceBoundsCheck(oldLen, low, high, high, lowType, highType, maxType, false)

			// Truncate ints bigger than uintptr. This is after the bounds
			// check so it's safe.
			if low.Type().IntTypeWidth() > b.ptrBits {
				low = b.CreateTrunc(low, b.uintptrType, "")
			}
			if high.Type().IntTypeWidth() > b.ptrBits {
				high = b.CreateTrunc(high, b.uintptrType, "")
			}

			newPtr := b.CreateInBoundsGEP(b.i8, oldPtr, []llvm.Value{low}, "")
			newLen := b.CreateSub(high, low, "")
			str := llvm.Undef(b.getLLVMRuntimeType("_string"))
			str = b.CreateInsertValue(str, newPtr, 0, "")
			str = b.CreateInsertValue(str, newLen, 1, "")
			return str, nil

		default:
			return llvm.Value{}, b.makeError(expr.Pos(), "unknown slice type: "+typ.String())
		}
	case *ssa.SliceToArrayPointer:
		// Conversion from a slice to an array pointer, as the name clearly
		// says. This requires a runtime check to make sure the slice is at
		// least as big as the array.
		slice := b.getValue(expr.X, getPos(expr))
		sliceLen := b.CreateExtractValue(slice, 1, "")
		arrayLen := expr.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Array).Len()
		b.createSliceToArrayPointerCheck(sliceLen, arrayLen)
		ptr := b.CreateExtractValue(slice, 0, "")
		return ptr, nil
	case *ssa.TypeAssert:
		return b.createTypeAssert(expr), nil
	case *ssa.UnOp:
		return b.createUnOp(expr)
	default:
		return llvm.Value{}, b.makeError(expr.Pos(), "todo: unknown expression: "+expr.String())
	}
}

func isByteSliceToStringComparison(expr *ssa.Convert) bool {
	if !isByteSliceToStringConvert(expr) {
		return false
	}
	comparison := adjacentComparison(expr, isStringComparisonOperand)
	return comparison != nil && isComparisonOp(comparison.Op)
}

// isStringComparisonOperand reports whether value cannot write memory or call
// code, so it is safe to run between a conversion and its comparison.
func isStringComparisonOperand(value ssa.Value) bool {
	switch value := value.(type) {
	case *ssa.UnOp:
		return value.Op == token.MUL
	case *ssa.Slice:
		basic, ok := value.X.Type().Underlying().(*types.Basic)
		return ok && basic.Info()&types.IsString != 0
	}
	return isByteSliceToStringConvert(value)
}

func isComparisonOp(op token.Token) bool {
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return true
	}
	return false
}

func isByteSliceToStringConvert(value ssa.Value) bool {
	expr, ok := value.(*ssa.Convert)
	if !ok {
		return false
	}
	target, ok := expr.Type().Underlying().(*types.Basic)
	if !ok || target.Info()&types.IsString == 0 {
		return false
	}
	source, ok := expr.X.Type().Underlying().(*types.Slice)
	if !ok {
		return false
	}
	element, ok := source.Elem().Underlying().(*types.Basic)
	return ok && element.Kind() == types.Byte
}

// nonEmptyOperand returns the other operand when x or y is a constant empty
// string, because comparing with "" only needs the length of the other one.
func nonEmptyOperand(x, y llvm.Value) llvm.Value {
	if isEmptyStringConst(y) {
		return x
	}
	if isEmptyStringConst(x) {
		return y
	}
	return llvm.Value{}
}

func isEmptyStringConst(v llvm.Value) bool {
	if !v.IsAConstantAggregateZero().IsNil() {
		return true
	}
	if v.IsAConstantStruct().IsNil() {
		return false
	}
	length := v.Operand(1)
	return !length.IsAConstantInt().IsNil() && length.ZExtValue() == 0
}

// createBinOp creates a LLVM binary operation (add, sub, mul, etc) for a Go
// binary operation. This is almost a direct mapping, but there are some subtle
// differences such as the requirement in LLVM IR that both sides must have the
// same type, even for bitshifts. Also, signedness in Go is encoded in the type
// and is encoded in the operation in LLVM IR: this is important for some
// operations such as divide.
func (b *builder) createBinOp(op token.Token, typ, ytyp types.Type, x, y llvm.Value, pos token.Pos) (llvm.Value, error) {
	switch typ := typ.Underlying().(type) {
	case *types.Basic:
		if typ.Info()&types.IsInteger != 0 {
			// Operations on integers
			signed := typ.Info()&types.IsUnsigned == 0
			switch op {
			case token.ADD: // +
				return b.CreateAdd(x, y, ""), nil
			case token.SUB: // -
				return b.CreateSub(x, y, ""), nil
			case token.MUL: // *
				return b.CreateMul(x, y, ""), nil
			case token.QUO, token.REM: // /, %
				// Check for a divide by zero. If y is zero, the Go
				// specification says that a runtime error must be triggered.
				b.createDivideByZeroCheck(y)

				if signed {
					// Deal with signed division overflow.
					// The LLVM LangRef says:
					//
					//   Overflow also leads to undefined behavior; this is a
					//   rare case, but can occur, for example, by doing a
					//   32-bit division of -2147483648 by -1.
					//
					// The Go specification however says this about division:
					//
					//   The one exception to this rule is that if the dividend
					//   x is the most negative value for the int type of x, the
					//   quotient q = x / -1 is equal to x (and r = 0) due to
					//   two's-complement integer overflow.
					//
					// In other words, in the special case that the lowest
					// possible signed integer is divided by -1, the result of
					// the division is the same as x (the dividend).
					// This is implemented by checking for this condition and
					// changing y to 1 if it occurs, for example for 32-bit
					// ints:
					//
					//   if x == -2147483648 && y == -1 {
					//       y = 1
					//   }
					//
					// Dividing x by 1 obviously returns x, therefore satisfying
					// the Go specification without a branch.
					llvmType := x.Type()
					minusOne := llvm.ConstSub(llvm.ConstInt(llvmType, 0, false), llvm.ConstInt(llvmType, 1, false))
					lowestInteger := llvm.ConstInt(x.Type(), 1<<(llvmType.IntTypeWidth()-1), false)
					yIsMinusOne := b.CreateICmp(llvm.IntEQ, y, minusOne, "")
					xIsLowestInteger := b.CreateICmp(llvm.IntEQ, x, lowestInteger, "")
					hasOverflow := b.CreateAnd(yIsMinusOne, xIsLowestInteger, "")
					y = b.CreateSelect(hasOverflow, llvm.ConstInt(llvmType, 1, true), y, "")

					if op == token.QUO {
						return b.CreateSDiv(x, y, ""), nil
					} else {
						return b.CreateSRem(x, y, ""), nil
					}
				} else {
					if op == token.QUO {
						return b.CreateUDiv(x, y, ""), nil
					} else {
						return b.CreateURem(x, y, ""), nil
					}
				}
			case token.AND: // &
				return b.CreateAnd(x, y, ""), nil
			case token.OR: // |
				return b.CreateOr(x, y, ""), nil
			case token.XOR: // ^
				return b.CreateXor(x, y, ""), nil
			case token.SHL, token.SHR:
				if ytyp.Underlying().(*types.Basic).Info()&types.IsUnsigned == 0 {
					// Ensure that y is not negative.
					b.createNegativeShiftCheck(y)
				}

				sizeX := b.targetData.TypeAllocSize(x.Type())
				sizeY := b.targetData.TypeAllocSize(y.Type())

				// Check if the shift is bigger than the bit-width of the shifted value.
				// This is UB in LLVM, so it needs to be handled separately.
				// The Go spec indirectly defines the result as 0.
				// Negative shifts are handled earlier, so we can treat y as unsigned.
				overshifted := b.CreateICmp(llvm.IntUGE, y, llvm.ConstInt(y.Type(), 8*sizeX, false), "shift.overflow")

				// Adjust the size of y to match x.
				switch {
				case sizeX > sizeY:
					y = b.CreateZExt(y, x.Type(), "")
				case sizeX < sizeY:
					// If it gets truncated, overshifted will be true and it will not matter.
					y = b.CreateTrunc(y, x.Type(), "")
				}

				// Create a shift operation.
				var val llvm.Value
				switch op {
				case token.SHL: // <<
					val = b.CreateShl(x, y, "")
				case token.SHR: // >>
					if signed {
						// Arithmetic right shifts work differently, since shifting a negative number right yields -1.
						// Cap the shift input rather than selecting the output.
						y = b.CreateSelect(overshifted, llvm.ConstInt(y.Type(), 8*sizeX-1, false), y, "shift.offset")
						return b.CreateAShr(x, y, ""), nil
					} else {
						val = b.CreateLShr(x, y, "")
					}
				default:
					panic("unreachable")
				}

				// Select between the shift result and zero depending on whether there was an overshift.
				return b.CreateSelect(overshifted, llvm.ConstInt(val.Type(), 0, false), val, "shift.result"), nil
			case token.EQL: // ==
				return b.CreateICmp(llvm.IntEQ, x, y, ""), nil
			case token.NEQ: // !=
				return b.CreateICmp(llvm.IntNE, x, y, ""), nil
			case token.AND_NOT: // &^
				// Go specific. Calculate "and not" with x & (~y)
				inv := b.CreateNot(y, "") // ~y
				return b.CreateAnd(x, inv, ""), nil
			case token.LSS: // <
				if signed {
					return b.CreateICmp(llvm.IntSLT, x, y, ""), nil
				} else {
					return b.CreateICmp(llvm.IntULT, x, y, ""), nil
				}
			case token.LEQ: // <=
				if signed {
					return b.CreateICmp(llvm.IntSLE, x, y, ""), nil
				} else {
					return b.CreateICmp(llvm.IntULE, x, y, ""), nil
				}
			case token.GTR: // >
				if signed {
					return b.CreateICmp(llvm.IntSGT, x, y, ""), nil
				} else {
					return b.CreateICmp(llvm.IntUGT, x, y, ""), nil
				}
			case token.GEQ: // >=
				if signed {
					return b.CreateICmp(llvm.IntSGE, x, y, ""), nil
				} else {
					return b.CreateICmp(llvm.IntUGE, x, y, ""), nil
				}
			default:
				panic("binop on integer: " + op.String())
			}
		} else if typ.Info()&types.IsFloat != 0 {
			// Operations on floats
			switch op {
			case token.ADD: // +
				return b.CreateFAdd(x, y, ""), nil
			case token.SUB: // -
				return b.CreateFSub(x, y, ""), nil
			case token.MUL: // *
				return b.CreateFMul(x, y, ""), nil
			case token.QUO: // /
				return b.CreateFDiv(x, y, ""), nil
			case token.EQL: // ==
				return b.CreateFCmp(llvm.FloatOEQ, x, y, ""), nil
			case token.NEQ: // !=
				return b.CreateFCmp(llvm.FloatUNE, x, y, ""), nil
			case token.LSS: // <
				return b.CreateFCmp(llvm.FloatOLT, x, y, ""), nil
			case token.LEQ: // <=
				return b.CreateFCmp(llvm.FloatOLE, x, y, ""), nil
			case token.GTR: // >
				return b.CreateFCmp(llvm.FloatOGT, x, y, ""), nil
			case token.GEQ: // >=
				return b.CreateFCmp(llvm.FloatOGE, x, y, ""), nil
			default:
				panic("binop on float: " + op.String())
			}
		} else if typ.Info()&types.IsComplex != 0 {
			r1 := b.CreateExtractValue(x, 0, "r1")
			r2 := b.CreateExtractValue(y, 0, "r2")
			i1 := b.CreateExtractValue(x, 1, "i1")
			i2 := b.CreateExtractValue(y, 1, "i2")
			switch op {
			case token.EQL: // ==
				req := b.CreateFCmp(llvm.FloatOEQ, r1, r2, "")
				ieq := b.CreateFCmp(llvm.FloatOEQ, i1, i2, "")
				return b.CreateAnd(req, ieq, ""), nil
			case token.NEQ: // !=
				req := b.CreateFCmp(llvm.FloatOEQ, r1, r2, "")
				ieq := b.CreateFCmp(llvm.FloatOEQ, i1, i2, "")
				neq := b.CreateAnd(req, ieq, "")
				return b.CreateNot(neq, ""), nil
			case token.ADD, token.SUB:
				var r, i llvm.Value
				switch op {
				case token.ADD:
					r = b.CreateFAdd(r1, r2, "")
					i = b.CreateFAdd(i1, i2, "")
				case token.SUB:
					r = b.CreateFSub(r1, r2, "")
					i = b.CreateFSub(i1, i2, "")
				default:
					panic("unreachable")
				}
				cplx := llvm.Undef(b.ctx.StructType([]llvm.Type{r.Type(), i.Type()}, false))
				cplx = b.CreateInsertValue(cplx, r, 0, "")
				cplx = b.CreateInsertValue(cplx, i, 1, "")
				return cplx, nil
			case token.MUL:
				// Complex multiplication follows the current implementation in
				// the Go compiler, with the difference that complex64
				// components are not first scaled up to float64 for increased
				// precision.
				// https://github.com/golang/go/blob/170b8b4b12be50eeccbcdadb8523fb4fc670ca72/src/cmd/compile/internal/gc/ssa.go#L2089-L2127
				// The implementation is as follows:
				//   r := real(a) * real(b) - imag(a) * imag(b)
				//   i := real(a) * imag(b) + imag(a) * real(b)
				// Note: this does NOT follow the C11 specification (annex G):
				// http://www.open-std.org/jtc1/sc22/wg14/www/docs/n1548.pdf#page=549
				// See https://github.com/golang/go/issues/29846 for a related
				// discussion.
				r := b.CreateFSub(b.CreateFMul(r1, r2, ""), b.CreateFMul(i1, i2, ""), "")
				i := b.CreateFAdd(b.CreateFMul(r1, i2, ""), b.CreateFMul(i1, r2, ""), "")
				cplx := llvm.Undef(b.ctx.StructType([]llvm.Type{r.Type(), i.Type()}, false))
				cplx = b.CreateInsertValue(cplx, r, 0, "")
				cplx = b.CreateInsertValue(cplx, i, 1, "")
				return cplx, nil
			case token.QUO:
				// Complex division.
				// Do this in a library call because it's too difficult to do
				// inline.
				switch r1.Type().TypeKind() {
				case llvm.FloatTypeKind:
					return b.createRuntimeCall("complex64div", []llvm.Value{x, y}, ""), nil
				case llvm.DoubleTypeKind:
					return b.createRuntimeCall("complex128div", []llvm.Value{x, y}, ""), nil
				default:
					panic("unexpected complex type")
				}
			default:
				panic("binop on complex: " + op.String())
			}
		} else if typ.Info()&types.IsBoolean != 0 {
			// Operations on booleans
			switch op {
			case token.EQL: // ==
				return b.CreateICmp(llvm.IntEQ, x, y, ""), nil
			case token.NEQ: // !=
				return b.CreateICmp(llvm.IntNE, x, y, ""), nil
			default:
				panic("binop on bool: " + op.String())
			}
		} else if typ.Kind() == types.UnsafePointer {
			// Operations on pointers
			switch op {
			case token.EQL: // ==
				return b.CreateICmp(llvm.IntEQ, x, y, ""), nil
			case token.NEQ: // !=
				return b.CreateICmp(llvm.IntNE, x, y, ""), nil
			default:
				panic("binop on pointer: " + op.String())
			}
		} else if typ.Info()&types.IsString != 0 {
			// Operations on strings
			switch op {
			case token.ADD: // +
				return b.createRuntimeCall("stringConcat", []llvm.Value{x, y}, ""), nil
			case token.EQL, token.NEQ: // ==, !=
				if s := nonEmptyOperand(x, y); !s.IsNil() {
					pred := llvm.IntEQ
					if op == token.NEQ {
						pred = llvm.IntNE
					}
					length := b.CreateExtractValue(s, 1, "")
					return b.CreateICmp(pred, length, llvm.ConstNull(length.Type()), ""), nil
				}
				result := b.createRuntimeCall("stringEqual", []llvm.Value{x, y}, "")
				if op == token.NEQ {
					result = b.CreateNot(result, "")
				}
				return result, nil
			case token.LSS: // x < y
				return b.createRuntimeCall("stringLess", []llvm.Value{x, y}, ""), nil
			case token.LEQ: // x <= y becomes NOT (y < x)
				result := b.createRuntimeCall("stringLess", []llvm.Value{y, x}, "")
				return b.CreateNot(result, ""), nil
			case token.GTR: // x > y becomes y < x
				return b.createRuntimeCall("stringLess", []llvm.Value{y, x}, ""), nil
			case token.GEQ: // x >= y becomes NOT (x < y)
				result := b.createRuntimeCall("stringLess", []llvm.Value{x, y}, "")
				return b.CreateNot(result, ""), nil
			default:
				panic("binop on string: " + op.String())
			}
		} else {
			return llvm.Value{}, b.makeError(pos, "todo: unknown basic type in binop: "+typ.String())
		}
	case *types.Signature:
		// Get raw scalars from the function value and compare those.
		// Function values may be implemented in multiple ways, but they all
		// have some way of getting a scalar value identifying the function.
		// This is safe: function pointers are generally not comparable
		// against each other, only against nil. So one of these has to be nil.
		x = b.extractFuncScalar(x)
		y = b.extractFuncScalar(y)
		switch op {
		case token.EQL: // ==
			return b.CreateICmp(llvm.IntEQ, x, y, ""), nil
		case token.NEQ: // !=
			return b.CreateICmp(llvm.IntNE, x, y, ""), nil
		default:
			return llvm.Value{}, b.makeError(pos, "binop on signature: "+op.String())
		}
	case *types.Interface:
		switch op {
		case token.EQL, token.NEQ: // ==, !=
			nilInterface := llvm.ConstNull(x.Type())
			var result llvm.Value
			if x == nilInterface || y == nilInterface {
				// An interface value is compared against nil.
				// This is a very common case and is easy to optimize: simply
				// compare the typecodes (of which one is nil).
				typecodeX := b.CreateExtractValue(x, 0, "")
				typecodeY := b.CreateExtractValue(y, 0, "")
				result = b.CreateICmp(llvm.IntEQ, typecodeX, typecodeY, "")
			} else {
				// Fall back to a full interface comparison.
				result = b.createRuntimeInvoke("interfaceEqual", []llvm.Value{x, y}, "")
			}
			if op == token.NEQ {
				result = b.CreateNot(result, "")
			}
			return result, nil
		default:
			return llvm.Value{}, b.makeError(pos, "binop on interface: "+op.String())
		}
	case *types.Chan, *types.Map, *types.Pointer:
		// Maps are in general not comparable, but can be compared against nil
		// (which is a nil pointer). This means they can be trivially compared
		// by treating them as a pointer.
		// Channels behave as pointers in that they are equal as long as they
		// are created with the same call to make or if both are nil.
		switch op {
		case token.EQL: // ==
			return b.CreateICmp(llvm.IntEQ, x, y, ""), nil
		case token.NEQ: // !=
			return b.CreateICmp(llvm.IntNE, x, y, ""), nil
		default:
			return llvm.Value{}, b.makeError(pos, "todo: binop on pointer: "+op.String())
		}
	case *types.Slice:
		// Slices are in general not comparable, but can be compared against
		// nil. Assume at least one of them is nil to make the code easier.
		xPtr := b.CreateExtractValue(x, 0, "")
		yPtr := b.CreateExtractValue(y, 0, "")
		switch op {
		case token.EQL: // ==
			return b.CreateICmp(llvm.IntEQ, xPtr, yPtr, ""), nil
		case token.NEQ: // !=
			return b.CreateICmp(llvm.IntNE, xPtr, yPtr, ""), nil
		default:
			return llvm.Value{}, b.makeError(pos, "todo: binop on slice: "+op.String())
		}
	case *types.Array:
		// Compare each array element and combine the result. From the spec:
		//     Array values are comparable if values of the array element type
		//     are comparable. Two array values are equal if their corresponding
		//     elements are equal.
		result := b.i1True
		canPanic := memCmpHasInterface(b.memCmpPattern(typ.Elem()))
		for i := 0; i < int(typ.Len()); i++ {
			xField := b.CreateExtractValue(x, i, "")
			yField := b.CreateExtractValue(y, i, "")
			var err error
			result, err = b.andEqual(result, canPanic, typ.Elem(), xField, yField, pos)
			if err != nil {
				return llvm.Value{}, err
			}
		}
		switch op {
		case token.EQL: // ==
			return result, nil
		case token.NEQ: // !=
			return b.CreateNot(result, ""), nil
		default:
			return llvm.Value{}, b.makeError(pos, "unknown: binop on struct: "+op.String())
		}
	case *types.Struct:
		// Compare each struct field and combine the result. From the spec:
		//     Struct values are comparable if all their fields are comparable.
		//     Two struct values are equal if their corresponding non-blank
		//     fields are equal.
		result := b.i1True
		for i := 0; i < typ.NumFields(); i++ {
			if typ.Field(i).Name() == "_" {
				// skip blank fields
				continue
			}
			fieldType := typ.Field(i).Type()
			xField := b.CreateExtractValue(x, i, "")
			yField := b.CreateExtractValue(y, i, "")
			var err error
			canPanic := memCmpHasInterface(b.memCmpPattern(fieldType))
			result, err = b.andEqual(result, canPanic, fieldType, xField, yField, pos)
			if err != nil {
				return llvm.Value{}, err
			}
		}
		switch op {
		case token.EQL: // ==
			return result, nil
		case token.NEQ: // !=
			return b.CreateNot(result, ""), nil
		default:
			return llvm.Value{}, b.makeError(pos, "unknown: binop on struct: "+op.String())
		}
	default:
		return llvm.Value{}, b.makeError(pos, "todo: binop type: "+typ.String())
	}
}

// andEqual returns result && x == y. If canPanic is set the comparison only runs
// when result is true, because the spec stops at the first mismatch.
// https://go.dev/ref/spec#Comparison_operators
func (b *builder) andEqual(result llvm.Value, canPanic bool, typ types.Type, x, y llvm.Value, pos token.Pos) (llvm.Value, error) {
	if !canPanic {
		equal, err := b.createBinOp(token.EQL, typ, typ, x, y, pos)
		if err != nil {
			return llvm.Value{}, err
		}
		return b.CreateAnd(result, equal, ""), nil
	}
	prevBlock := b.GetInsertBlock()
	nextBlock := b.insertBasicBlock("cmp.next")
	cmpBlock := b.insertBasicBlock("cmp.field")
	b.CreateCondBr(result, cmpBlock, nextBlock)
	b.SetInsertPointAtEnd(cmpBlock)
	equal, err := b.createBinOp(token.EQL, typ, typ, x, y, pos)
	if err != nil {
		return llvm.Value{}, err
	}
	cmpEnd := b.GetInsertBlock()
	b.CreateBr(nextBlock)
	b.SetInsertPointAtEnd(nextBlock)
	if b.currentBlockInfo != nil {
		b.currentBlockInfo.exit = nextBlock
	}
	phi := b.CreatePHI(b.i1, "")
	phi.AddIncoming([]llvm.Value{b.i1False, equal}, []llvm.BasicBlock{prevBlock, cmpEnd})
	return phi, nil
}

// createConst creates a LLVM constant value from a Go constant.
func (c *context) createConst(expr *ssa.Const, pos token.Pos) llvm.Value {
	switch typ := expr.Type().Underlying().(type) {
	case *types.Basic:
		llvmType := c.getLLVMType(typ)
		if typ.Info()&types.IsBoolean != 0 {
			if constant.BoolVal(expr.Value) {
				return c.i1True
			}
			return c.i1False
		} else if typ.Info()&types.IsString != 0 {
			str := constant.StringVal(expr.Value)
			strLen := llvm.ConstInt(c.uintptrType, uint64(len(str)), false)
			var strPtr llvm.Value
			if str != "" {
				objname := c.pkg.Path() + "$string"
				globalType := llvm.ArrayType(c.i8, len(str))
				global := llvm.AddGlobal(c.mod, globalType, objname)
				global.SetInitializer(c.ctx.ConstString(str, false))
				global.SetLinkage(llvm.InternalLinkage)
				global.SetGlobalConstant(true)
				global.SetUnnamedAddr(true)
				global.SetAlignment(1)
				if c.Debug {
					// Unfortunately, expr.Pos() is always token.NoPos.
					position := c.program.Fset.Position(pos)
					diglobal := c.dibuilder.CreateGlobalVariableExpression(llvm.Metadata{}, llvm.DIGlobalVariableExpression{
						File:        c.getDIFile(position.Filename),
						Line:        position.Line,
						Type:        c.getDIType(types.NewArray(types.Typ[types.Byte], int64(len(str)))),
						LocalToUnit: true,
						Expr:        c.dibuilder.CreateExpression(nil),
					})
					global.AddMetadata(0, diglobal)
				}
				strPtr = global
			} else {
				strPtr = c.dataPtrNull
			}
			strObj := llvm.ConstNamedStruct(c.getLLVMRuntimeType("_string"), []llvm.Value{strPtr, strLen})
			return strObj
		} else if typ.Kind() == types.UnsafePointer {
			if !expr.IsNil() {
				value, _ := constant.Uint64Val(constant.ToInt(expr.Value))
				return llvm.ConstIntToPtr(llvm.ConstInt(c.uintptrType, value, false), c.dataPtrType)
			}
			return c.dataPtrNull
		} else if typ.Info()&types.IsUnsigned != 0 {
			n, _ := constant.Uint64Val(constant.ToInt(expr.Value))
			return llvm.ConstInt(llvmType, n, false)
		} else if typ.Info()&types.IsInteger != 0 { // signed
			n, _ := constant.Int64Val(constant.ToInt(expr.Value))
			return llvm.ConstInt(llvmType, uint64(n), true)
		} else if typ.Info()&types.IsFloat != 0 {
			n, _ := constant.Float64Val(expr.Value)
			return llvm.ConstFloat(llvmType, n)
		} else if typ.Kind() == types.Complex64 {
			r := c.createConst(ssa.NewConst(constant.Real(expr.Value), types.Typ[types.Float32]), pos)
			i := c.createConst(ssa.NewConst(constant.Imag(expr.Value), types.Typ[types.Float32]), pos)
			return c.ctx.ConstStruct([]llvm.Value{r, i}, false)
		} else if typ.Kind() == types.Complex128 {
			r := c.createConst(ssa.NewConst(constant.Real(expr.Value), types.Typ[types.Float64]), pos)
			i := c.createConst(ssa.NewConst(constant.Imag(expr.Value), types.Typ[types.Float64]), pos)
			return c.ctx.ConstStruct([]llvm.Value{r, i}, false)
		} else {
			panic("unknown constant of basic type: " + expr.String())
		}
	case *types.Chan:
		if expr.Value != nil {
			panic("expected nil chan constant")
		}
		return llvm.ConstNull(c.getLLVMType(expr.Type()))
	case *types.Signature:
		if expr.Value != nil {
			panic("expected nil signature constant")
		}
		return llvm.ConstNull(c.getLLVMType(expr.Type()))
	case *types.Interface:
		if expr.Value != nil {
			panic("expected nil interface constant")
		}
		// Create a generic nil interface with no dynamic type (typecode=0).
		fields := []llvm.Value{
			c.uintptrZero,
			c.dataPtrNull,
		}
		return llvm.ConstNamedStruct(c.getLLVMRuntimeType("_interface"), fields)
	case *types.Pointer:
		if expr.Value != nil {
			panic("expected nil pointer constant")
		}
		return c.dataPtrNull
	case *types.Array:
		if expr.Value != nil {
			panic("expected nil array constant")
		}
		return llvm.ConstNull(c.getLLVMType(expr.Type()))
	case *types.Slice:
		if expr.Value != nil {
			panic("expected nil slice constant")
		}
		return c.ctx.ConstStruct([]llvm.Value{
			c.dataPtrNull, // backing array
			c.uintptrZero, // len
			c.uintptrZero, // cap
		}, false)
	case *types.Struct:
		if expr.Value != nil {
			panic("expected nil struct constant")
		}
		return llvm.ConstNull(c.getLLVMType(expr.Type()))
	case *types.Map:
		if !expr.IsNil() {
			// I believe this is not allowed by the Go spec.
			panic("non-nil map constant")
		}
		llvmType := c.getLLVMType(typ)
		return llvm.ConstNull(llvmType)
	default:
		panic("unknown constant: " + expr.String())
	}
}

// createConvert creates a Go type conversion instruction.
func (b *builder) createConvert(typeFrom, typeTo types.Type, value llvm.Value, pos token.Pos) (llvm.Value, error) {
	llvmTypeFrom := value.Type()
	llvmTypeTo := b.getLLVMType(typeTo)

	// Conversion between unsafe.Pointer and uintptr.
	isPtrFrom := isPointer(typeFrom.Underlying())
	isPtrTo := isPointer(typeTo.Underlying())
	if isPtrFrom && !isPtrTo {
		return b.CreatePtrToInt(value, llvmTypeTo, ""), nil
	} else if !isPtrFrom && isPtrTo {
		return b.CreateIntToPtr(value, llvmTypeTo, ""), nil
	}

	// Conversion between pointers and unsafe.Pointer.
	if isPtrFrom && isPtrTo {
		return value, nil
	}

	switch typeTo := typeTo.Underlying().(type) {
	case *types.Basic:
		sizeFrom := b.targetData.TypeAllocSize(llvmTypeFrom)

		if typeTo.Info()&types.IsString != 0 {
			switch typeFrom := typeFrom.Underlying().(type) {
			case *types.Basic:
				// Assume a Unicode code point, as that is the only possible
				// value here.
				// Cast to an i32 value as expected by
				// runtime.stringFromUnicode.
				if sizeFrom > 4 {
					value = b.CreateTrunc(value, b.i32, "")
				} else if sizeFrom < 4 && typeTo.Info()&types.IsUnsigned != 0 {
					value = b.CreateZExt(value, b.i32, "")
				} else if sizeFrom < 4 {
					value = b.CreateSExt(value, b.i32, "")
				}
				return b.createRuntimeCall("stringFromUnicode", []llvm.Value{value}, ""), nil
			case *types.Slice:
				switch typeFrom.Elem().Underlying().(*types.Basic).Kind() {
				case types.Byte:
					return b.createRuntimeCall("stringFromBytes", []llvm.Value{value}, ""), nil
				case types.Rune:
					return b.createRuntimeCall("stringFromRunes", []llvm.Value{value}, ""), nil
				default:
					return llvm.Value{}, b.makeError(pos, "todo: convert to string: "+typeFrom.String())
				}
			default:
				return llvm.Value{}, b.makeError(pos, "todo: convert to string: "+typeFrom.String())
			}
		}

		typeFrom := typeFrom.Underlying().(*types.Basic)
		sizeTo := b.targetData.TypeAllocSize(llvmTypeTo)

		if typeFrom.Info()&types.IsInteger != 0 && typeTo.Info()&types.IsInteger != 0 {
			// Conversion between two integers.
			if sizeFrom > sizeTo {
				return b.CreateTrunc(value, llvmTypeTo, ""), nil
			} else if typeFrom.Info()&types.IsUnsigned != 0 { // if unsigned
				return b.CreateZExt(value, llvmTypeTo, ""), nil
			} else { // if signed
				return b.CreateSExt(value, llvmTypeTo, ""), nil
			}
		}

		if typeFrom.Info()&types.IsFloat != 0 && typeTo.Info()&types.IsFloat != 0 {
			// Conversion between two floats.
			if sizeFrom > sizeTo {
				return b.CreateFPTrunc(value, llvmTypeTo, ""), nil
			} else if sizeFrom < sizeTo {
				return b.CreateFPExt(value, llvmTypeTo, ""), nil
			} else {
				return value, nil
			}
		}

		if typeFrom.Info()&types.IsFloat != 0 && typeTo.Info()&types.IsInteger != 0 {
			// Conversion from float to int.
			// Passing an out-of-bounds float to LLVM would cause UB, so that UB is trapped by select instructions.
			// The Go specification says that this should be implementation-defined behavior.
			// This implements saturating behavior, except that NaN is mapped to the minimum value.
			var significandBits int
			switch typeFrom.Kind() {
			case types.Float32:
				significandBits = 24
			case types.Float64:
				significandBits = 53
			}
			if typeTo.Info()&types.IsUnsigned != 0 { // if unsigned
				// Select the maximum value for this unsigned integer type.
				max := ^(^uint64(0) << uint(llvmTypeTo.IntTypeWidth()))
				maxFloat := float64(max)
				if bits.Len64(max) > significandBits {
					// Round the max down to fit within the significand.
					maxFloat = float64(max & (^uint64(0) << uint(bits.Len64(max)-significandBits)))
				}

				// Check if the value is in-bounds (0 <= value <= max).
				positive := b.CreateFCmp(llvm.FloatOLE, llvm.ConstNull(llvmTypeFrom), value, "positive")
				withinMax := b.CreateFCmp(llvm.FloatOLE, value, llvm.ConstFloat(llvmTypeFrom, maxFloat), "withinmax")
				inBounds := b.CreateAnd(positive, withinMax, "inbounds")

				// Assuming that the value is out-of-bounds, select a saturated value.
				saturated := b.CreateSelect(positive,
					llvm.ConstInt(llvmTypeTo, max, false), // value > max
					llvm.ConstNull(llvmTypeTo),            // value < 0 (or NaN)
					"saturated",
				)

				// Do a normal conversion.
				normal := b.CreateFPToUI(value, llvmTypeTo, "normal")

				return b.CreateSelect(inBounds, normal, saturated, ""), nil
			} else { // if signed
				// Select the minimum value for this signed integer type.
				min := uint64(1) << uint(llvmTypeTo.IntTypeWidth()-1)
				minFloat := -float64(min)

				// Select the maximum value for this signed integer type.
				max := ^(^uint64(0) << uint(llvmTypeTo.IntTypeWidth()-1))
				maxFloat := float64(max)
				if bits.Len64(max) > significandBits {
					// Round the max down to fit within the significand.
					maxFloat = float64(max & (^uint64(0) << uint(bits.Len64(max)-significandBits)))
				}

				// Check if the value is in-bounds (min <= value <= max).
				aboveMin := b.CreateFCmp(llvm.FloatOLE, llvm.ConstFloat(llvmTypeFrom, minFloat), value, "abovemin")
				belowMax := b.CreateFCmp(llvm.FloatOLE, value, llvm.ConstFloat(llvmTypeFrom, maxFloat), "belowmax")
				inBounds := b.CreateAnd(aboveMin, belowMax, "inbounds")

				// Assuming that the value is out-of-bounds, select a saturated value.
				saturated := b.CreateSelect(aboveMin,
					llvm.ConstInt(llvmTypeTo, max, false), // value > max
					llvm.ConstInt(llvmTypeTo, min, false), // value < min
					"saturated",
				)

				// Map NaN to 0.
				saturated = b.CreateSelect(b.CreateFCmp(llvm.FloatUNO, value, value, "isnan"),
					llvm.ConstNull(llvmTypeTo),
					saturated,
					"remapped",
				)

				// Do a normal conversion.
				normal := b.CreateFPToSI(value, llvmTypeTo, "normal")

				return b.CreateSelect(inBounds, normal, saturated, ""), nil
			}
		}

		if typeFrom.Info()&types.IsInteger != 0 && typeTo.Info()&types.IsFloat != 0 {
			// Conversion from int to float.
			if typeFrom.Info()&types.IsUnsigned != 0 { // if unsigned
				return b.CreateUIToFP(value, llvmTypeTo, ""), nil
			} else { // if signed
				return b.CreateSIToFP(value, llvmTypeTo, ""), nil
			}
		}

		if typeFrom.Kind() == types.Complex128 && typeTo.Kind() == types.Complex64 {
			// Conversion from complex128 to complex64.
			r := b.CreateExtractValue(value, 0, "real.f64")
			i := b.CreateExtractValue(value, 1, "imag.f64")
			r = b.CreateFPTrunc(r, b.ctx.FloatType(), "real.f32")
			i = b.CreateFPTrunc(i, b.ctx.FloatType(), "imag.f32")
			cplx := llvm.Undef(b.ctx.StructType([]llvm.Type{b.ctx.FloatType(), b.ctx.FloatType()}, false))
			cplx = b.CreateInsertValue(cplx, r, 0, "")
			cplx = b.CreateInsertValue(cplx, i, 1, "")
			return cplx, nil
		}

		if typeFrom.Kind() == types.Complex64 && typeTo.Kind() == types.Complex128 {
			// Conversion from complex64 to complex128.
			r := b.CreateExtractValue(value, 0, "real.f32")
			i := b.CreateExtractValue(value, 1, "imag.f32")
			r = b.CreateFPExt(r, b.ctx.DoubleType(), "real.f64")
			i = b.CreateFPExt(i, b.ctx.DoubleType(), "imag.f64")
			cplx := llvm.Undef(b.ctx.StructType([]llvm.Type{b.ctx.DoubleType(), b.ctx.DoubleType()}, false))
			cplx = b.CreateInsertValue(cplx, r, 0, "")
			cplx = b.CreateInsertValue(cplx, i, 1, "")
			return cplx, nil
		}

		return llvm.Value{}, b.makeError(pos, "todo: convert: basic non-integer type: "+typeFrom.String()+" -> "+typeTo.String())

	case *types.Slice:
		if basic, ok := typeFrom.Underlying().(*types.Basic); !ok || basic.Info()&types.IsString == 0 {
			panic("can only convert from a string to a slice")
		}

		elemType := typeTo.Elem().Underlying().(*types.Basic) // must be byte or rune
		switch elemType.Kind() {
		case types.Byte:
			return b.createRuntimeCall("stringToBytes", []llvm.Value{value}, ""), nil
		case types.Rune:
			return b.createRuntimeCall("stringToRunes", []llvm.Value{value}, ""), nil
		default:
			panic("unexpected type in string to slice conversion")
		}

	default:
		return llvm.Value{}, b.makeError(pos, "todo: convert "+typeTo.String()+" <- "+typeFrom.String())
	}
}

// skipsLoad reports whether the dereference unop loads no memory. This occurs
// for zero-length data and for the operand of unsafe.Sizeof or unsafe.Alignof.
func (c *context) skipsLoad(unop *ssa.UnOp) bool {
	valueType := c.getLLVMType(unop.X.Type().Underlying().(*types.Pointer).Elem())
	if c.targetData.TypeAllocSize(valueType) == 0 {
		return true
	}
	// The operand of unsafe.Sizeof and unsafe.Alignof is never evaluated in
	// Go, but SSA still emits the load (for example for generic code like
	// unsafe.Sizeof(*(*T)(nil))). Don't load, so a nil pointer doesn't panic.
	return onlyUsedForTypeInfo(unop)
}

// onlyUsedForTypeInfo returns whether the value is used exclusively as the
// argument of unsafe.Sizeof or unsafe.Alignof, which only look at its type.
func onlyUsedForTypeInfo(v ssa.Value) bool {
	refs := v.Referrers()
	if refs == nil {
		return false
	}
	found := false
	for _, ref := range *refs {
		if dr, ok := ref.(*ssa.DebugRef); ok {
			// A named variable (y := *x) means the load is observable in Go,
			// so it must still happen (and may panic).
			if _, isIdent := dr.Expr.(*ast.Ident); isIdent {
				return false
			}
			continue
		}
		call, ok := ref.(*ssa.Call)
		if !ok {
			return false
		}
		builtin, ok := call.Call.Value.(*ssa.Builtin)
		if !ok || (builtin.Name() != "Sizeof" && builtin.Name() != "Alignof") {
			return false
		}
		found = true
	}
	return found
}

// createUnOp creates LLVM IR for a given Go unary operation.
// Most unary operators are pretty simple, such as the not and minus operator
// which can all be directly lowered to IR. However, there is also the channel
// receive operator which is handled in the runtime directly.
func (b *builder) createUnOp(unop *ssa.UnOp) (llvm.Value, error) {
	if unop.Op == token.MUL {
		if value := b.createDarwinCgoImportDynamicLoad(unop); !value.IsNil() {
			return value, nil
		}
	}
	if unop.Op == token.MUL {
		switch ptr := unop.X.(type) {
		case *ssa.Alloc:
			if store := b.capturedStore(ptr); store != nil {
				return b.getValue(store.Val, getPos(unop)), nil
			}
		case *ssa.FreeVar:
			if b.freeVarByValue(ptr) {
				return b.locals[ptr], nil
			}
		}
	}
	x := b.getValue(unop.X, getPos(unop))
	switch unop.Op {
	case token.NOT: // !x
		return b.CreateNot(x, ""), nil
	case token.SUB: // -x
		if typ, ok := unop.X.Type().Underlying().(*types.Basic); ok {
			if typ.Info()&types.IsInteger != 0 {
				return b.CreateSub(llvm.ConstInt(x.Type(), 0, false), x, ""), nil
			} else if typ.Info()&types.IsFloat != 0 {
				return b.CreateFNeg(x, ""), nil
			} else if typ.Info()&types.IsComplex != 0 {
				// Negate both components of the complex number.
				r := b.CreateExtractValue(x, 0, "r")
				i := b.CreateExtractValue(x, 1, "i")
				r = b.CreateFNeg(r, "")
				i = b.CreateFNeg(i, "")
				cplx := llvm.Undef(x.Type())
				cplx = b.CreateInsertValue(cplx, r, 0, "")
				cplx = b.CreateInsertValue(cplx, i, 1, "")
				return cplx, nil
			} else {
				return llvm.Value{}, b.makeError(unop.Pos(), "todo: unknown basic type for negate: "+typ.String())
			}
		} else {
			return llvm.Value{}, b.makeError(unop.Pos(), "todo: unknown type for negate: "+unop.X.Type().Underlying().String())
		}
	case token.MUL: // *x, dereference pointer
		valueType := b.getLLVMType(unop.X.Type().Underlying().(*types.Pointer).Elem())
		if strings.HasSuffix(unop.X.String(), "$funcaddr") {
			// CGo function pointer. The cgo part has rewritten CGo function
			// pointers as stub global variables of the form:
			//     var C.add unsafe.Pointer
			// Instead of a load from the global, create a bitcast of the
			// function pointer itself.
			name := strings.TrimSuffix(unop.X.(*ssa.Global).Name(), "$funcaddr")
			pkg := b.fn.Pkg
			if pkg == nil {
				pkg = b.fn.Origin().Pkg
			}
			_, fn := b.getFunction(pkg.Members[name].(*ssa.Function))
			if fn.IsNil() {
				return llvm.Value{}, b.makeError(unop.Pos(), "cgo function not found: "+name)
			}
			return fn, nil
		} else if b.skipsLoad(unop) {
			return llvm.ConstNull(valueType), nil
		} else {
			b.createNilCheck(unop.X, x, "deref")
			if b.canUseDereferencePointer(unop) {
				return x, nil
			}
			return b.loadFromStorage(x, unop.Type(), ""), nil
		}
	case token.XOR: // ^x, toggle all bits in integer
		return b.CreateXor(x, llvm.ConstAllOnes(x.Type()), ""), nil
	case token.ARROW: // <-x, receive from channel
		return b.createChanRecv(unop), nil
	default:
		return llvm.Value{}, b.makeError(unop.Pos(), "todo: unknown unop")
	}
}

func isStringConcat(v ssa.Value) bool {
	bin, ok := v.(*ssa.BinOp)
	if !ok || bin.Op != token.ADD {
		return false
	}
	basic, ok := bin.Type().Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

// fuseStringConcat reports whether chained string concatenations are fused.
// Fusing adds runtime functions that small programs do not win back at -opt=z.
func (c *context) fuseStringConcat() bool {
	return c.SizeLevel < 2
}

// isFusedStringConcat reports whether bin is a string concatenation whose only
// use is another string concatenation in the same block.
func (c *context) isFusedStringConcat(bin *ssa.BinOp) bool {
	if !c.fuseStringConcat() || !isStringConcat(bin) {
		return false
	}
	var user *ssa.BinOp
	for _, referrer := range *bin.Referrers() {
		switch referrer := referrer.(type) {
		case *ssa.DebugRef:
			if _, ok := referrer.Object().(*types.Var); ok {
				return false
			}
		case *ssa.BinOp:
			if user != nil {
				return false
			}
			user = referrer
		default:
			return false
		}
	}
	return user != nil && isStringConcat(user) && user.Block() == bin.Block()
}

// stringConcatParts appends the operands of bin and of the fused
// concatenations it uses, in order.
func (c *context) stringConcatParts(bin *ssa.BinOp, parts []ssa.Value) []ssa.Value {
	for _, v := range []ssa.Value{bin.X, bin.Y} {
		if inner, ok := v.(*ssa.BinOp); ok && c.isFusedStringConcat(inner) {
			parts = c.stringConcatParts(inner, parts)
		} else {
			parts = append(parts, v)
		}
	}
	return parts
}

func (b *builder) createStringConcatN(expr *ssa.BinOp, parts []ssa.Value) llvm.Value {
	nonEmpty := parts[:0]
	for _, part := range parts {
		if c, ok := part.(*ssa.Const); !ok || (c.Value != nil && constant.StringVal(c.Value) != "") {
			nonEmpty = append(nonEmpty, part)
		}
	}
	parts = nonEmpty
	switch len(parts) {
	case 0:
		return llvm.ConstNull(b.getLLVMType(expr.Type()))
	case 1:
		return b.getValue(parts[0], expr.Pos())
	case 2:
		x := b.getValue(parts[0], expr.Pos())
		y := b.getValue(parts[1], expr.Pos())
		return b.createRuntimeCall("stringConcat", []llvm.Value{x, y}, "")
	case 3, 4:
		args := make([]llvm.Value, len(parts))
		for i, part := range parts {
			args[i] = b.getValue(part, part.Pos())
		}
		return b.createRuntimeCall("stringConcat"+strconv.Itoa(len(parts)), args, "")
	}
	stringType := b.getLLVMRuntimeType("_string")
	arrayType := llvm.ArrayType(stringType, len(parts))
	array, size := b.createTemporaryAlloca(arrayType, "concat.parts")
	for i, part := range parts {
		gep := b.CreateInBoundsGEP(arrayType, array, []llvm.Value{
			llvm.ConstInt(b.ctx.Int32Type(), 0, false),
			llvm.ConstInt(b.ctx.Int32Type(), uint64(i), false),
		}, "")
		b.CreateStore(b.getValue(part, part.Pos()), gep)
	}
	n := llvm.ConstInt(b.uintptrType, uint64(len(parts)), false)
	result := b.createRuntimeCall("stringConcatN", []llvm.Value{array, n}, "")
	b.emitLifetimeEnd(array, size)
	return result
}
