package compiler

// This file contains helper functions to create calls to LLVM intrinsics.

import (
	"go/token"
	"strconv"
	"strings"

	"github.com/tinygo-org/tinygo/internal/llvmutil"
	"tinygo.org/x/go-llvm"
)

// Define unimplemented intrinsic functions.
//
// Some functions are either normally implemented in Go assembly (like
// sync/atomic functions) or intentionally left undefined to be implemented
// directly in the compiler (like runtime/volatile functions). Either way, look
// for these and implement them if this is the case.
func (b *builder) defineIntrinsicFunction() {
	name := b.fn.RelString(nil)
	switch {
	case name == "runtime.memcpy" || name == "runtime.memmove":
		b.createMemoryCopyImpl()
	case name == "runtime.memzero":
		b.createMemoryZeroImpl()
	case name == "runtime.KeepAlive":
		b.createKeepAliveImpl()
	case name == "machine.keepAliveNoEscape":
		b.createMachineKeepAliveImpl()
	case strings.HasPrefix(name, "runtime/volatile.Load"):
		b.createVolatileLoad()
	case strings.HasPrefix(name, "runtime/volatile.Store"):
		b.createVolatileStore()
	case strings.HasPrefix(name, "(*runtime/volatile.Register"):
		b.createVolatileRegisterMethod()
	case armEventInstructions[name] != "":
		b.createFunctionStart(true)
		b.emitARMEvent(armEventInstructions[name])
		b.CreateRetVoid()
	case strings.HasPrefix(name, "sync/atomic.") && token.IsExported(b.fn.Name()):
		b.createFunctionStart(true)
		returnValue := b.createAtomicOp(b.fn.Name())
		if !returnValue.IsNil() {
			b.CreateRet(returnValue)
		} else {
			b.CreateRetVoid()
		}
	}
}

// createMemoryCopyImpl creates a call to a builtin LLVM memcpy or memmove
// function, declaring this function if needed. These calls are treated
// specially by optimization passes possibly resulting in better generated code,
// and will otherwise be lowered to regular libc memcpy/memmove calls.
func (b *builder) createMemoryCopyImpl() {
	b.createFunctionStart(true)
	params := b.fn.Params[0:3]
	b.createMemCopy(
		b.fn.Name(),
		b.getValue(params[0], getPos(b.fn)),
		b.getValue(params[1], getPos(b.fn)),
		b.getValue(params[2], getPos(b.fn)),
	)
	b.CreateRetVoid()
}

func (b *builder) createMemCopy(kind string, dst, src, len llvm.Value) llvm.Value {
	fnName := "llvm." + kind + ".p0.p0.i" + strconv.Itoa(b.ptrBits)
	llvmFn := b.mod.NamedFunction(fnName)
	if llvmFn.IsNil() {
		fnType := llvm.FunctionType(b.void, []llvm.Type{b.dataPtrType, b.dataPtrType, b.uintptrType, b.i1}, false)
		llvmFn = llvm.AddFunction(b.mod, fnName, fnType)
	}
	return b.CreateCall(llvmFn.GlobalValueType(), llvmFn, []llvm.Value{dst, src, len, b.i1False}, "")
}

// addMemCopyAlignment sets the alignment of typ on both pointers of a memory
// copy. LLVM may turn the copy into loads and stores with this alignment. An
// unaligned pointer load can be split into bytes, which hides it from the GC.
func (b *builder) addMemCopyAlignment(call llvm.Value, typ llvm.Type) {
	align := b.targetData.ABITypeAlignment(typ)
	if align > 1 {
		alignAttr := b.ctx.CreateEnumAttribute(llvm.AttributeKindID("align"), uint64(align))
		call.AddCallSiteAttribute(1, alignAttr)
		call.AddCallSiteAttribute(2, alignAttr)
	}
}

// createMemoryZeroImpl creates calls to llvm.memset.* to zero a block of
// memory, declaring the function if needed. These calls will be lowered to
// regular libc memset calls if they aren't optimized out in a different way.
func (b *builder) createMemoryZeroImpl() {
	b.createFunctionStart(true)
	llvmFn := b.getMemsetFunc()
	params := []llvm.Value{
		b.getValue(b.fn.Params[0], getPos(b.fn)),
		llvm.ConstInt(b.i8, 0, false),
		b.getValue(b.fn.Params[1], getPos(b.fn)),
		b.i1False,
	}
	b.CreateCall(llvmFn.GlobalValueType(), llvmFn, params, "")
	b.CreateRetVoid()
}

// Return the llvm.memset.p0.i8 function declaration.
func (c *context) getMemsetFunc() llvm.Value {
	return llvmutil.GetMemsetFunc(c.mod, c.uintptrType)
}

// createKeepAlive creates the runtime.KeepAlive function. It is implemented
// using inline assembly.
func (b *builder) createKeepAliveImpl() {
	b.createFunctionStart(true)

	// Get the underlying value of the interface value.
	interfaceValue := b.getValue(b.fn.Params[0], getPos(b.fn))
	pointerValue := b.CreateExtractValue(interfaceValue, 1, "")

	// Create an equivalent of the following C code, which is basically just a
	// nop but ensures the pointerValue is kept alive:
	//
	//     __asm__ __volatile__("" : : "r"(pointerValue))
	//
	// It should be portable to basically everything as the "r" register type
	// exists basically everywhere.
	asmType := llvm.FunctionType(b.void, []llvm.Type{b.dataPtrType}, false)
	asmFn := llvm.InlineAsm(asmType, "", "r", true, false, 0, false)
	b.createCall(asmType, asmFn, []llvm.Value{pointerValue}, "")

	b.CreateRetVoid()
}

// createAbiEscapeImpl implements the generic internal/abi.Escape function. It
// currently only supports pointer types.
func (b *builder) createAbiEscapeImpl() {
	b.createFunctionStart(true)

	// The first parameter is assumed to be a pointer. This is checked at the
	// call site of createAbiEscapeImpl.
	pointerValue := b.getValue(b.fn.Params[0], getPos(b.fn))

	// Create an equivalent of the following C code, which is basically just a
	// nop but ensures the pointerValue is kept alive:
	//
	//     __asm__ __volatile__("" : : "r"(pointerValue))
	//
	// It should be portable to basically everything as the "r" register type
	// exists basically everywhere.
	asmType := llvm.FunctionType(b.dataPtrType, []llvm.Type{b.dataPtrType}, false)
	asmFn := llvm.InlineAsm(asmType, "", "=r,0", true, false, 0, false)
	result := b.createCall(asmType, asmFn, []llvm.Value{pointerValue}, "")

	b.CreateRet(result)
}

// Implement machine.keepAliveNoEscape, which makes sure the compiler keeps the
// pointer parameter alive until this point (for GC).
func (b *builder) createMachineKeepAliveImpl() {
	b.createFunctionStart(true)
	pointerValue := b.getValue(b.fn.Params[0], getPos(b.fn))

	// See createKeepAliveImpl for details.
	asmType := llvm.FunctionType(b.void, []llvm.Type{b.dataPtrType}, false)
	asmFn := llvm.InlineAsm(asmType, "", "r", true, false, 0, false)
	b.createCall(asmType, asmFn, []llvm.Value{pointerValue}, "")

	b.CreateRetVoid()
}

var mathToLLVMMapping = map[string]string{
	"math.Acos":  "llvm.acos.f64",
	"math.Asin":  "llvm.asin.f64",
	"math.Atan":  "llvm.atan.f64",
	"math.Atan2": "llvm.atan2.f64",
	"math.Ceil":  "llvm.ceil.f64",
	"math.Cos":   "llvm.cos.f64",
	"math.Cosh":  "llvm.cosh.f64",
	"math.Exp":   "llvm.exp.f64",
	"math.Exp2":  "llvm.exp2.f64",
	"math.Floor": "llvm.floor.f64",
	"math.Log":   "llvm.log.f64",
	"math.Sin":   "llvm.sin.f64",
	"math.Sinh":  "llvm.sinh.f64",
	"math.Sqrt":  "llvm.sqrt.f64",
	"math.Tan":   "llvm.tan.f64",
	"math.Tanh":  "llvm.tanh.f64",
	"math.Trunc": "llvm.trunc.f64",
}

// defineMathOp defines a math function body as a call to a LLVM intrinsic,
// instead of the regular Go implementation. This allows LLVM to reason about
// the math operation and (depending on the architecture) allows it to lower the
// operation to very fast floating point instructions. If this is not possible,
// LLVM will emit a call to a libm function that implements the same operation.
//
// One example of an optimization that LLVM can do is to convert
// float32(math.Sqrt(float64(v))) to a 32-bit floating point operation, which is
// beneficial on architectures where 64-bit floating point operations are (much)
// more expensive than 32-bit ones.
func (b *builder) defineMathOp() bool {
	llvmName, ok := mathToLLVMMapping[b.fn.RelString(nil)]
	if !ok {
		return false
	}
	if strings.HasPrefix(b.Triple, "avr") {
		// LLVM assumes the traditional AVR ABI where double is 32 bits and
		// therefore does not provide f64 runtime libcalls for sin and cos.
		// TinyGo uses 64-bit doubles on AVR, which picolibc supports directly.
		switch b.fn.Name() {
		case "Cos":
			llvmName = "cos"
		case "Sin":
			llvmName = "sin"
		}
	}
	if strings.HasSuffix(b.Triple, "-wasi") || llvm.VersionMajor < 19 {
		// We don't have a real libc for wasip2. Until that is fixed, we need to
		// limit math intrinsics on WASI to a subset supported natively in
		// WebAssembly.
		// Also, since we don't know the specific libc we will target, disallow
		// these for all WASI targets.
		//
		// We also need to limit ourselves to LLVM 19 and above for the extended
		// set of math intrinsics, see:
		// https://discourse.llvm.org/t/rfc-all-the-math-intrinsics/78294
		switch b.fn.Name() {
		case "Ceil", "Exp", "Exp2", "Floor", "Log", "Sqrt", "Trunc":
		default:
			return false
		}
	}
	b.createFunctionStart(true)
	llvmFn := b.mod.NamedFunction(llvmName)
	if llvmFn.IsNil() {
		// The intrinsic doesn't exist yet, so declare it.
		var llvmType llvm.Type
		switch b.fn.Name() {
		case "Atan2":
			// double atan2(double %y, double %x)
			llvmType = llvm.FunctionType(b.ctx.DoubleType(), []llvm.Type{b.ctx.DoubleType(), b.ctx.DoubleType()}, false)
		default:
			// double foo(double %x)
			llvmType = llvm.FunctionType(b.ctx.DoubleType(), []llvm.Type{b.ctx.DoubleType()}, false)
		}
		llvmFn = llvm.AddFunction(b.mod, llvmName, llvmType)
	}
	// Create a call to the intrinsic.
	args := make([]llvm.Value, len(b.fn.Params))
	for i, param := range b.fn.Params {
		args[i] = b.getValue(param, getPos(b.fn))
	}
	result := b.CreateCall(llvmFn.GlobalValueType(), llvmFn, args, "")
	b.CreateRet(result)
	return true
}

func (b *builder) defineCryptoIntrinsic() bool {
	if b.fn.Pkg.Pkg.Path() != "crypto/internal/constanttime" {
		return false
	}

	switch b.fn.Name() {
	case "boolToUint8":
		b.createFunctionStart(true)
		param := b.getValue(b.fn.Params[0], b.fn.Pos())
		result := b.CreateZExt(param, b.i8, "")
		b.CreateRet(result)
		return true
	}

	return false
}

// createMathBitsReturn returns the two results of a math/bits function.
func (b *builder) createMathBitsReturn(a, c llvm.Value) {
	retType := b.llvmFn.GlobalValueType().ReturnType()
	result := llvm.Undef(retType)
	result = b.CreateInsertValue(result, a, 0, "")
	result = b.CreateInsertValue(result, c, 1, "")
	b.CreateRet(result)
}

// defineMathBitsOverflow defines Add or Sub with a carry using two calls to
// llvm.uadd.with.overflow or llvm.usub.with.overflow.
func (b *builder) defineMathBitsOverflow(op string) bool {
	b.createFunctionStart(true)
	x := b.getValue(b.fn.Params[0], b.fn.Pos())
	y := b.getValue(b.fn.Params[1], b.fn.Pos())
	carry := b.getValue(b.fn.Params[2], b.fn.Pos())
	valueType := x.Type()
	intrinsicName := "llvm." + op + ".with.overflow.i" + strconv.Itoa(valueType.IntTypeWidth())
	resultType := b.ctx.StructType([]llvm.Type{valueType, b.i1}, false)
	llvmFnType := llvm.FunctionType(resultType, []llvm.Type{valueType, valueType}, false)
	llvmFn := b.mod.NamedFunction(intrinsicName)
	if llvmFn.IsNil() {
		llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
	}
	// The carry input must be 0 or 1, so at most one of the two steps overflows.
	r1 := b.createCall(llvmFnType, llvmFn, []llvm.Value{x, y}, "")
	r2 := b.createCall(llvmFnType, llvmFn, []llvm.Value{b.CreateExtractValue(r1, 0, ""), carry}, "")
	carryOut := b.CreateOr(b.CreateExtractValue(r1, 1, ""), b.CreateExtractValue(r2, 1, ""), "")
	b.createMathBitsReturn(b.CreateExtractValue(r2, 0, ""), b.CreateZExt(carryOut, valueType, ""))
	return true
}

// Implement most math/bits functions.
//
// This implements the functions that operate on bits, and Add, Sub and Mul for
// 64-bit values.
func (b *builder) defineMathBitsIntrinsic() bool {
	if b.fn.Pkg.Pkg.Path() != "math/bits" {
		return false
	}
	name := b.fn.Name()
	switch name {
	case "Mul", "Mul64", "Add", "Add64", "Sub", "Sub64":
		// The 32-bit forms in Go already use 64-bit arithmetic, which is
		// faster on wasm than the overflow intrinsics.
		if b.getLLVMType(b.fn.Params[0].Type()).IntTypeWidth() != 64 {
			return false
		}
	}
	switch name {
	case "Mul", "Mul64":
		b.createFunctionStart(true)
		x := b.getValue(b.fn.Params[0], b.fn.Pos())
		y := b.getValue(b.fn.Params[1], b.fn.Pos())
		valueType := x.Type()
		wideType := b.ctx.IntType(valueType.IntTypeWidth() * 2)
		product := b.CreateNUWMul(b.CreateZExt(x, wideType, ""), b.CreateZExt(y, wideType, ""), "")
		hi := b.CreateTrunc(b.CreateLShr(product, llvm.ConstInt(wideType, uint64(valueType.IntTypeWidth()), false), ""), valueType, "")
		lo := b.CreateTrunc(product, valueType, "")
		b.createMathBitsReturn(hi, lo)
		return true
	case "Sub", "Sub64":
		if b.archFamily() != "wasm32" || !b.hasFeature("wide-arithmetic") {
			return b.defineMathBitsOverflow("usub")
		}
		// An i128 subtraction lowers to i64.sub128, see
		// https://github.com/WebAssembly/wide-arithmetic/blob/main/proposals/wide-arithmetic/Overview.md
		b.createFunctionStart(true)
		x := b.getValue(b.fn.Params[0], b.fn.Pos())
		y := b.getValue(b.fn.Params[1], b.fn.Pos())
		borrow := b.getValue(b.fn.Params[2], b.fn.Pos())
		wideType := b.ctx.IntType(128)
		diff := b.CreateSub(b.CreateZExt(x, wideType, ""), b.CreateZExt(y, wideType, ""), "")
		diff = b.CreateSub(diff, b.CreateZExt(borrow, wideType, ""), "")
		borrowOut := b.CreateTrunc(b.CreateLShr(diff, llvm.ConstInt(wideType, 127, false), ""), x.Type(), "")
		b.createMathBitsReturn(b.CreateTrunc(diff, x.Type(), ""), borrowOut)
		return true
	case "Add", "Add64":
		return b.defineMathBitsOverflow("uadd")
	}
	switch name {
	case "LeadingZeros", "LeadingZeros8", "LeadingZeros16", "LeadingZeros32", "LeadingZeros64",
		"TrailingZeros", "TrailingZeros8", "TrailingZeros16", "TrailingZeros32", "TrailingZeros64":
		b.createFunctionStart(true)
		param := b.getValue(b.fn.Params[0], b.fn.Pos())
		valueType := param.Type()
		var intrinsicName string
		if strings.HasPrefix(name, "Leading") { // LeadingZeros
			intrinsicName = "llvm.ctlz.i" + strconv.Itoa(valueType.IntTypeWidth())
		} else { // TrailingZeros
			intrinsicName = "llvm.cttz.i" + strconv.Itoa(valueType.IntTypeWidth())
		}
		llvmFn := b.mod.NamedFunction(intrinsicName)
		llvmFnType := llvm.FunctionType(valueType, []llvm.Type{valueType, b.i1}, false)
		if llvmFn.IsNil() {
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
		}
		result := b.createCall(llvmFnType, llvmFn, []llvm.Value{
			param,
			b.i1False,
		}, "")
		result = b.createZExtOrTrunc(result, b.intType)
		b.CreateRet(result)
		return true
	case "Len", "Len8", "Len16", "Len32", "Len64":
		// bits.Len can be implemented as:
		//     (unsafe.Sizeof(v) * 8) -  bits.LeadingZeros(n)
		// Not sure why this isn't already done in the standard library, as it
		// is much simpler than a lookup table.
		b.createFunctionStart(true)
		param := b.getValue(b.fn.Params[0], b.fn.Pos())
		valueType := param.Type()
		valueBits := valueType.IntTypeWidth()
		intrinsicName := "llvm.ctlz.i" + strconv.Itoa(valueBits)
		llvmFn := b.mod.NamedFunction(intrinsicName)
		llvmFnType := llvm.FunctionType(valueType, []llvm.Type{valueType, b.i1}, false)
		if llvmFn.IsNil() {
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
		}
		result := b.createCall(llvmFnType, llvmFn, []llvm.Value{
			param,
			b.i1False,
		}, "")
		result = b.createZExtOrTrunc(result, b.intType)
		maxLen := llvm.ConstInt(b.intType, uint64(valueBits), false) // number of bits in the value
		result = b.CreateSub(maxLen, result, "")
		b.CreateRet(result)
		return true
	case "OnesCount", "OnesCount8", "OnesCount16", "OnesCount32", "OnesCount64":
		b.createFunctionStart(true)
		param := b.getValue(b.fn.Params[0], b.fn.Pos())
		valueType := param.Type()
		intrinsicName := "llvm.ctpop.i" + strconv.Itoa(valueType.IntTypeWidth())
		llvmFn := b.mod.NamedFunction(intrinsicName)
		llvmFnType := llvm.FunctionType(valueType, []llvm.Type{valueType}, false)
		if llvmFn.IsNil() {
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
		}
		result := b.createCall(llvmFnType, llvmFn, []llvm.Value{param}, "")
		result = b.createZExtOrTrunc(result, b.intType)
		b.CreateRet(result)
		return true
	case "Reverse", "Reverse8", "Reverse16", "Reverse32", "Reverse64",
		"ReverseBytes", "ReverseBytes16", "ReverseBytes32", "ReverseBytes64":
		b.createFunctionStart(true)
		param := b.getValue(b.fn.Params[0], b.fn.Pos())
		valueType := param.Type()
		var intrinsicName string
		if strings.HasPrefix(name, "ReverseBytes") {
			intrinsicName = "llvm.bswap.i" + strconv.Itoa(valueType.IntTypeWidth())
		} else { // Reverse
			intrinsicName = "llvm.bitreverse.i" + strconv.Itoa(valueType.IntTypeWidth())
		}
		llvmFn := b.mod.NamedFunction(intrinsicName)
		llvmFnType := llvm.FunctionType(valueType, []llvm.Type{valueType}, false)
		if llvmFn.IsNil() {
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
		}
		result := b.createCall(llvmFnType, llvmFn, []llvm.Value{param}, "")
		b.CreateRet(result)
		return true
	case "RotateLeft", "RotateLeft8", "RotateLeft16", "RotateLeft32", "RotateLeft64":
		// Warning: the documentation says these functions must be constant time.
		// I do not think LLVM guarantees this, but there's a good chance LLVM
		// already recognized the rotate instruction so it probably won't get
		// any _worse_ by implementing these rotate functions.
		b.createFunctionStart(true)
		x := b.getValue(b.fn.Params[0], b.fn.Pos())
		k := b.getValue(b.fn.Params[1], b.fn.Pos())
		valueType := x.Type()
		intrinsicName := "llvm.fshl.i" + strconv.Itoa(valueType.IntTypeWidth())
		llvmFn := b.mod.NamedFunction(intrinsicName)
		llvmFnType := llvm.FunctionType(valueType, []llvm.Type{valueType, valueType, valueType}, false)
		if llvmFn.IsNil() {
			llvmFn = llvm.AddFunction(b.mod, intrinsicName, llvmFnType)
		}
		k = b.createZExtOrTrunc(k, valueType)
		result := b.createCall(llvmFnType, llvmFn, []llvm.Value{x, x, k}, "")
		b.CreateRet(result)
		return true
	default:
		return false
	}
}
