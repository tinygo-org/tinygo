package compiler

// This file implements the syscall.Syscall and syscall.Syscall6 instructions as
// compiler builtins.

import (
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ssa"
	"tinygo.org/x/go-llvm"
)

// createRawSyscall creates a system call with the provided system call number
// and returns the result as a single integer (the system call result). The
// result is not further interpreted (with the exception of MIPS to use the same
// return value everywhere).
func (b *builder) createRawSyscall(call *ssa.CallCommon) (llvm.Value, error) {
	num := b.getValue(call.Args[0], getPos(call))
	switch {
	case b.GOARCH == "amd64" && b.GOOS == "linux":
		// Sources:
		//   https://stackoverflow.com/a/2538212
		//   https://en.wikibooks.org/wiki/X86_Assembly/Interfacing_with_Linux#syscall
		args := []llvm.Value{num}
		argTypes := []llvm.Type{b.uintptrType}
		// Constraints will look something like:
		//   "={rax},0,{rdi},{rsi},{rdx},{r10},{r8},{r9},~{rcx},~{r11}"
		var constraints strings.Builder
		constraints.WriteString("={rax},0")
		for i, arg := range call.Args[1:] {
			constraints.WriteString("," + [...]string{
				"{rdi}",
				"{rsi}",
				"{rdx}",
				"{r10}",
				"{r8}",
				"{r9}",
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		// rcx and r11 are clobbered by the syscall, so make sure they are not used
		constraints.WriteString(",~{rcx},~{r11}")
		fnType := llvm.FunctionType(b.uintptrType, argTypes, false)
		target := llvm.InlineAsm(fnType, "syscall", constraints.String(), true, false, llvm.InlineAsmDialectIntel, false)
		return b.CreateCall(fnType, target, args, ""), nil

	case b.GOARCH == "386" && b.GOOS == "linux":
		// Sources:
		//   syscall(2) man page
		//   https://stackoverflow.com/a/2538212
		//   https://en.wikibooks.org/wiki/X86_Assembly/Interfacing_with_Linux#int_0x80
		args := []llvm.Value{num}
		argTypes := []llvm.Type{b.uintptrType}
		// Constraints will look something like:
		//   "={eax},0,{ebx},{ecx},{edx},{esi},{edi},{ebp}"
		var constraints strings.Builder
		constraints.WriteString("={eax},0")
		for i, arg := range call.Args[1:] {
			constraints.WriteString("," + [...]string{
				"{ebx}",
				"{ecx}",
				"{edx}",
				"{esi}",
				"{edi}",
				"{ebp}",
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		fnType := llvm.FunctionType(b.uintptrType, argTypes, false)
		target := llvm.InlineAsm(fnType, "int 0x80", constraints.String(), true, false, llvm.InlineAsmDialectIntel, false)
		return b.CreateCall(fnType, target, args, ""), nil

	case b.GOARCH == "arm" && b.GOOS == "linux":
		if arch := b.archFamily(); arch != "arm" {
			// Some targets pretend to be linux/arm for compatibility but aren't
			// actually such a system. Make sure we emit an error instead of
			// creating inline assembly that will fail to compile.
			// See: https://github.com/tinygo-org/tinygo/issues/4959
			return llvm.Value{}, b.makeError(call.Pos(), "system calls are not supported: target emulates a linux/arm system on "+arch)
		}

		// Implement the EABI system call convention for Linux.
		// Source: syscall(2) man page.
		args := []llvm.Value{}
		argTypes := []llvm.Type{}
		// Constraints will look something like:
		//   ={r0},0,{r1},{r2},{r7},~{r3}
		var constraints strings.Builder
		constraints.WriteString("={r0}")
		for i, arg := range call.Args[1:] {
			constraints.WriteString("," + [...]string{
				"0", // tie to output
				"{r1}",
				"{r2}",
				"{r3}",
				"{r4}",
				"{r5}",
				"{r6}",
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		args = append(args, num)
		argTypes = append(argTypes, b.uintptrType)
		constraints.WriteString(",{r7}") // syscall number
		for i := len(call.Args) - 1; i < 4; i++ {
			// r0-r3 get clobbered after the syscall returns
			constraints.WriteString(",~{r" + strconv.Itoa(i) + "}")
		}
		fnType := llvm.FunctionType(b.uintptrType, argTypes, false)
		target := llvm.InlineAsm(fnType, "svc #0", constraints.String(), true, false, 0, false)
		return b.CreateCall(fnType, target, args, ""), nil

	case b.GOARCH == "arm64" && b.GOOS == "linux":
		// Source: syscall(2) man page.
		args := []llvm.Value{}
		argTypes := []llvm.Type{}
		// Constraints will look something like:
		//   ={x0},0,{x1},{x2},{x8},~{x3},~{x4},~{x5},~{x6},~{x7},~{x16},~{x17}
		var constraints strings.Builder
		constraints.WriteString("={x0}")
		for i, arg := range call.Args[1:] {
			constraints.WriteString("," + [...]string{
				"0", // tie to output
				"{x1}",
				"{x2}",
				"{x3}",
				"{x4}",
				"{x5}",
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		args = append(args, num)
		argTypes = append(argTypes, b.uintptrType)
		constraints.WriteString(",{x8}") // syscall number
		for i := len(call.Args) - 1; i < 8; i++ {
			// x0-x7 may get clobbered during the syscall following the aarch64
			// calling convention.
			constraints.WriteString(",~{x" + strconv.Itoa(i) + "}")
		}
		constraints.WriteString(",~{x16},~{x17}") // scratch registers
		fnType := llvm.FunctionType(b.uintptrType, argTypes, false)
		target := llvm.InlineAsm(fnType, "svc #0", constraints.String(), true, false, 0, false)
		return b.CreateCall(fnType, target, args, ""), nil

	case (b.GOARCH == "mips" || b.GOARCH == "mipsle") && b.GOOS == "linux":
		// Implement the system call convention for Linux.
		// Source: syscall(2) man page and musl:
		// https://git.musl-libc.org/cgit/musl/tree/arch/mips/syscall_arch.h
		// Also useful:
		// https://web.archive.org/web/20220529105937/https://www.linux-mips.org/wiki/Syscall
		// The syscall number goes in r2, the result also in r2.
		// Register r7 is both an input parameter and an output parameter: if it
		// is non-zero, the system call failed and r2 is the error code.
		// The code below implements the O32 syscall ABI, not the N32 ABI. It
		// could implement both at the same time if needed (like what appears to
		// be done in musl) by forcing arg5-arg7 into the right registers but
		// letting the compiler decide the registers should result in _slightly_
		// faster and smaller code.
		args := []llvm.Value{num}
		argTypes := []llvm.Type{b.uintptrType}
		var constraints strings.Builder
		constraints.WriteString("={$2},={$7},0")
		syscallParams := call.Args[1:]
		if len(syscallParams) > 7 {
			// There is one syscall that uses 7 parameters: sync_file_range.
			// But only 7, not more. Go however only has Syscall6 and Syscall9.
			// Therefore, we can ignore the remaining parameters.
			syscallParams = syscallParams[:7]
		}
		for i, arg := range syscallParams {
			constraints.WriteString("," + [...]string{
				"{$4}", // arg1
				"{$5}", // arg2
				"{$6}", // arg3
				"1",    // arg4, error return
				"r",    // arg5 on the stack
				"r",    // arg6 on the stack
				"r",    // arg7 on the stack
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		// Create assembly code.
		// Parameters beyond the first 4 are passed on the stack instead of in
		// registers in the O32 syscall ABI.
		// We need ".set noat" because LLVM might pick register $1 ($at) as the
		// register for a parameter and apparently this is not allowed on MIPS
		// unless you use this specific pragma.
		asm := "syscall"
		switch len(syscallParams) {
		case 5:
			asm = "" +
				".set noat\n" +
				"subu $$sp, $$sp, 32\n" +
				"sw $7, 16($$sp)\n" + // arg5
				"syscall\n" +
				"addu $$sp, $$sp, 32\n" +
				".set at\n"
		case 6:
			asm = "" +
				".set noat\n" +
				"subu $$sp, $$sp, 32\n" +
				"sw $7, 16($$sp)\n" + // arg5
				"sw $8, 20($$sp)\n" + // arg6
				"syscall\n" +
				"addu $$sp, $$sp, 32\n" +
				".set at\n"
		case 7:
			asm = "" +
				".set noat\n" +
				"subu $$sp, $$sp, 32\n" +
				"sw $7, 16($$sp)\n" + // arg5
				"sw $8, 20($$sp)\n" + // arg6
				"sw $9, 24($$sp)\n" + // arg7
				"syscall\n" +
				"addu $$sp, $$sp, 32\n" +
				".set at\n"
		}
		constraints.WriteString(",~{$3},~{$4},~{$5},~{$6},~{$8},~{$9},~{$10},~{$11},~{$12},~{$13},~{$14},~{$15},~{$24},~{$25},~{hi},~{lo},~{memory}")
		returnType := b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType}, false)
		fnType := llvm.FunctionType(returnType, argTypes, false)
		target := llvm.InlineAsm(fnType, asm, constraints.String(), true, true, 0, false)
		call := b.CreateCall(fnType, target, args, "")
		resultCode := b.CreateExtractValue(call, 0, "") // r2
		errorFlag := b.CreateExtractValue(call, 1, "")  // r7
		// Pseudocode to return the result with the same convention as other
		// archs:
		//    return (errorFlag != 0) ? -resultCode : resultCode;
		// At least on QEMU with the O32 ABI, the error code is always positive.
		isError := b.CreateICmp(llvm.IntNE, errorFlag, b.uintptrZero, "")
		negativeResult := b.CreateSub(b.uintptrZero, resultCode, "")
		result := b.CreateSelect(isError, negativeResult, resultCode, "")
		return result, nil

	case b.GOARCH == "riscv64" && b.GOOS == "linux":
		// Source: syscall(2) man page and musl:
		// https://git.musl-libc.org/cgit/musl/tree/arch/riscv64/syscall_arch.h
		args := []llvm.Value{}
		argTypes := []llvm.Type{}
		// Constraints will look something like:
		//   ={a0},0,{a1},{a2},{a7},~{memory}
		var constraints strings.Builder
		constraints.WriteString("={a0}")
		for i, arg := range call.Args[1:] {
			constraints.WriteString("," + [...]string{
				"0", // tie to output
				"{a1}",
				"{a2}",
				"{a3}",
				"{a4}",
				"{a5}",
			}[i])
			llvmValue := b.getValue(arg, getPos(call))
			args = append(args, llvmValue)
			argTypes = append(argTypes, llvmValue.Type())
		}
		args = append(args, num)
		argTypes = append(argTypes, b.uintptrType)
		constraints.WriteString(",{a7},~{memory}") // syscall number
		fnType := llvm.FunctionType(b.uintptrType, argTypes, false)
		target := llvm.InlineAsm(fnType, "ecall", constraints.String(), true, false, 0, false)
		return b.CreateCall(fnType, target, args, ""), nil

	default:
		return llvm.Value{}, b.makeError(call.Pos(), "unknown GOOS/GOARCH for syscall: "+b.GOOS+"/"+b.GOARCH)
	}
}

// createSyscall emits instructions for the syscall.Syscall* family of
// functions, depending on the target OS/arch.
func (b *builder) createSyscall(call *ssa.CallCommon) (llvm.Value, error) {
	switch b.GOOS {
	case "linux":
		syscallResult, err := b.createRawSyscall(call)
		if err != nil {
			return syscallResult, err
		}
		// Return values: r0, r1 uintptr, err Errno
		// Pseudocode:
		//     var err uintptr
		//     if syscallResult < 0 && syscallResult > -4096 {
		//         err = -syscallResult
		//         syscallResult = ^uintptr(0)
		//     }
		//     return syscallResult, 0, err
		inrange1 := b.CreateICmp(llvm.IntSLT, syscallResult, b.uintptrZero, "")
		inrange2 := b.CreateICmp(llvm.IntSGT, syscallResult, llvm.ConstInt(b.uintptrType, 0xfffffffffffff000, true), "") // -4096
		hasError := b.CreateAnd(inrange1, inrange2, "")
		r1 := b.CreateSelect(hasError, llvm.ConstAllOnes(b.uintptrType), syscallResult, "")
		errResult := b.CreateSelect(hasError, b.CreateSub(b.uintptrZero, syscallResult, ""), b.uintptrZero, "syscallError")
		retval := llvm.Undef(b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType, b.uintptrType}, false))
		retval = b.CreateInsertValue(retval, r1, 0, "")
		retval = b.CreateInsertValue(retval, b.uintptrZero, 1, "")
		retval = b.CreateInsertValue(retval, errResult, 2, "")
		return retval, nil
	case "darwin":
		return b.createDarwinSyscall(call)
	case "windows":
		// On Windows, syscall.Syscall* is basically just a function pointer
		// call. This is complicated in gc because of stack switching and the
		// different ABI, but easy in TinyGo: just call the function pointer.
		// The signature looks like this:
		//   func Syscall(trap, nargs, a1, a2, a3 uintptr) (r1, r2 uintptr, err Errno)

		isI386 := strings.HasPrefix(b.Triple, "i386-")

		// Prepare input values.
		var paramTypes []llvm.Type
		var params []llvm.Value
		for _, val := range call.Args[2:] {
			param := b.getValue(val, getPos(call))
			params = append(params, param)
			paramTypes = append(paramTypes, param.Type())
		}
		llvmType := llvm.FunctionType(b.uintptrType, paramTypes, false)
		fn := b.getValue(call.Args[0], getPos(call))
		fnPtr := b.CreateIntToPtr(fn, b.dataPtrType, "")

		// Prepare some functions that will be called later.
		setLastError := b.mod.NamedFunction("SetLastError")
		if setLastError.IsNil() {
			llvmType := llvm.FunctionType(b.void, []llvm.Type{b.i32}, false)
			setLastError = llvm.AddFunction(b.mod, "SetLastError", llvmType)
			if isI386 {
				setLastError.SetFunctionCallConv(llvm.X86StdcallCallConv)
			}
		}
		getLastError := b.mod.NamedFunction("GetLastError")
		if getLastError.IsNil() {
			llvmType := llvm.FunctionType(b.i32, nil, false)
			getLastError = llvm.AddFunction(b.mod, "GetLastError", llvmType)
			if isI386 {
				getLastError.SetFunctionCallConv(llvm.X86StdcallCallConv)
			}
		}

		// Now do the actual call. Pseudocode:
		//     SetLastError(0)
		//     r1 = trap(a1, a2, a3, ...)
		//     err = uintptr(GetLastError())
		//     return r1, 0, err
		// Note that SetLastError/GetLastError could be replaced with direct
		// access to the thread control block, which is probably smaller and
		// faster. The Go runtime does this in assembly.
		// On windows/386, we also need to save/restore the stack pointer. I'm
		// not entirely sure why this is needed, but without it these calls
		// change the stack pointer leading to a crash soon after.
		setLastErrorCall := b.CreateCall(setLastError.GlobalValueType(), setLastError, []llvm.Value{llvm.ConstNull(b.i32)}, "")
		var sp llvm.Value
		if isI386 {
			setLastErrorCall.SetInstructionCallConv(llvm.X86StdcallCallConv)
			sp = b.readStackPointer()
		}
		syscallResult := b.CreateCall(llvmType, fnPtr, params, "")
		if isI386 {
			syscallResult.SetInstructionCallConv(llvm.X86StdcallCallConv)
			b.writeStackPointer(sp)
		}
		errResult := b.CreateCall(getLastError.GlobalValueType(), getLastError, nil, "err")
		if isI386 {
			errResult.SetInstructionCallConv(llvm.X86StdcallCallConv)
		}
		if b.uintptrType != b.i32 {
			errResult = b.CreateZExt(errResult, b.uintptrType, "err.uintptr")
		}

		// Return r1, 0, err
		retval := llvm.ConstNull(b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType, b.uintptrType}, false))
		retval = b.CreateInsertValue(retval, syscallResult, 0, "")
		retval = b.CreateInsertValue(retval, errResult, 2, "")
		return retval, nil

	default:
		return llvm.Value{}, b.makeError(call.Pos(), "unknown GOOS/GOARCH for syscall: "+b.GOOS+"/"+b.GOARCH)
	}
}

// createDarwinSyscall emits a direct system call. The carry flag is set on error.
// See src/syscall/asm_darwin_arm64.s and asm_darwin_amd64.s in upstream Go.
func (b *builder) createDarwinSyscall(call *ssa.CallCommon) (llvm.Value, error) {
	var regs []string
	var asm, clobbers string
	num := b.getValue(call.Args[0], getPos(call))
	switch b.GOARCH {
	case "arm64":
		regs = []string{"x16", "x0", "x1", "x2", "x3", "x4", "x5"}
		asm = "svc #0x80\ncset $0, cs"
		clobbers = ",~{x6},~{x7},~{x8},~{x9},~{x10},~{x11},~{x12},~{x13},~{x14},~{x15},~{x17},~{cc},~{memory}"
	case "amd64":
		regs = []string{"rax", "rdi", "rsi", "rdx", "r10", "r8", "r9"}
		asm = "syscall\nsetc ${0:b}\nmovzbq ${0:b}, $0"
		clobbers = ",~{rcx},~{r11},~{flags},~{memory}"
		num = b.CreateAdd(num, llvm.ConstInt(b.uintptrType, 0x2000000, false), "")
	default:
		return llvm.Value{}, b.makeError(call.Pos(), "unknown GOARCH for darwin syscall: "+b.GOARCH)
	}
	if len(call.Args)-1 > len(regs)-1 {
		return llvm.Value{}, b.makeError(call.Pos(), "too many arguments for darwin syscall")
	}

	// All registers are outputs because the kernel may change them. Only
	// the registers that carry arguments are inputs, like upstream.
	args := []llvm.Value{num}
	for _, arg := range call.Args[1:] {
		args = append(args, b.getValue(arg, getPos(call)))
	}
	var constraints strings.Builder
	constraints.WriteString("=&r")
	for _, reg := range regs {
		constraints.WriteString(",={" + reg + "}")
	}
	argTypes := make([]llvm.Type, len(args))
	for i := range args {
		constraints.WriteString("," + strconv.Itoa(i+1))
		argTypes[i] = b.uintptrType
	}
	constraints.WriteString(clobbers)
	resultTypes := make([]llvm.Type, len(regs)+1)
	for i := range resultTypes {
		resultTypes[i] = b.uintptrType
	}
	fnType := llvm.FunctionType(b.ctx.StructType(resultTypes, false), argTypes, false)
	target := llvm.InlineAsm(fnType, asm, constraints.String(), true, false, 0, false)
	result := b.CreateCall(fnType, target, args, "")

	// Results are in x0 and x1 on arm64, rax and rdx on amd64.
	r1Index, r2Index := 2, 3
	if b.GOARCH == "amd64" {
		r1Index, r2Index = 1, 4
	}
	carry := b.CreateExtractValue(result, 0, "")
	r1 := b.CreateExtractValue(result, r1Index, "")
	r2 := b.CreateExtractValue(result, r2Index, "")

	// On error return -1, 0, errno.
	isError := b.CreateICmp(llvm.IntNE, carry, b.uintptrZero, "")
	allOnes := llvm.ConstAllOnes(b.uintptrType)
	retval := llvm.Undef(b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType, b.uintptrType}, false))
	retval = b.CreateInsertValue(retval, b.CreateSelect(isError, allOnes, r1, ""), 0, "")
	retval = b.CreateInsertValue(retval, b.CreateSelect(isError, b.uintptrZero, r2, ""), 1, "")
	retval = b.CreateInsertValue(retval, b.CreateSelect(isError, r1, b.uintptrZero, ""), 2, "")
	return retval, nil
}

// createSyscalln emits instructions for the syscall.syscalln function on
// Windows. This handles the variadic calling convention used in Go 1.26+:
//
//	func syscalln(fn, n uintptr, args ...uintptr) (r1, r2 uintptr, err Errno)
//
// The function generates a switch on n to dispatch to the correct fixed-argument
// function pointer call with SetLastError(0)/GetLastError() wrapping.
func (b *builder) createSyscalln(call *ssa.CallCommon) (llvm.Value, error) {
	const maxArgs = 18 // Windows syscalls support up to 18 args

	isI386 := strings.HasPrefix(b.Triple, "i386-")

	// Get the function pointer (call.Args[0]) and n (call.Args[1]).
	fn := b.getValue(call.Args[0], getPos(call))
	fnPtr := b.CreateIntToPtr(fn, b.dataPtrType, "")
	n := b.getValue(call.Args[1], getPos(call))

	// Get the variadic args slice (call.Args[2]).
	// In SSA, the variadic slice is the third argument.
	var argsPtr llvm.Value
	if len(call.Args) > 2 {
		argsSlice := b.getValue(call.Args[2], getPos(call))
		argsPtr = b.CreateExtractValue(argsSlice, 0, "args.data")
	} else {
		argsPtr = b.dataPtrNull
	}

	// Prepare SetLastError and GetLastError.
	setLastError := b.mod.NamedFunction("SetLastError")
	if setLastError.IsNil() {
		llvmType := llvm.FunctionType(b.void, []llvm.Type{b.i32}, false)
		setLastError = llvm.AddFunction(b.mod, "SetLastError", llvmType)
		if isI386 {
			setLastError.SetFunctionCallConv(llvm.X86StdcallCallConv)
		}
	}
	getLastError := b.mod.NamedFunction("GetLastError")
	if getLastError.IsNil() {
		llvmType := llvm.FunctionType(b.i32, nil, false)
		getLastError = llvm.AddFunction(b.mod, "GetLastError", llvmType)
		if isI386 {
			getLastError.SetFunctionCallConv(llvm.X86StdcallCallConv)
		}
	}

	retType := b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType, b.uintptrType}, false)

	// Create the merge block where all cases converge.
	mergeBB := b.insertBasicBlock("syscalln.merge")

	// Create the default (panic) block.
	panicBB := b.insertBasicBlock("syscalln.panic")

	// Create the switch on n.
	sw := b.CreateSwitch(n, panicBB, maxArgs+1)

	// We'll collect blocks and values for the PHI node.
	var incomingVals []llvm.Value
	var incomingBlocks []llvm.BasicBlock

	// Generate a case for each arg count 0..maxArgs.
	for i := 0; i <= maxArgs; i++ {
		caseBB := b.insertBasicBlock("syscalln.case" + strconv.Itoa(i))
		sw.AddCase(llvm.ConstInt(b.uintptrType, uint64(i), false), caseBB)
		b.SetInsertPointAtEnd(caseBB)

		// Load args[0] through args[i-1] from the slice data pointer.
		var params []llvm.Value
		var paramTypes []llvm.Type
		for j := 0; j < i; j++ {
			gep := b.CreateInBoundsGEP(b.uintptrType, argsPtr, []llvm.Value{
				llvm.ConstInt(b.i32, uint64(j), false),
			}, "")
			arg := b.CreateLoad(b.uintptrType, gep, "")
			params = append(params, arg)
			paramTypes = append(paramTypes, b.uintptrType)
		}

		// SetLastError(0)
		setCall := b.CreateCall(setLastError.GlobalValueType(), setLastError, []llvm.Value{llvm.ConstNull(b.i32)}, "")
		var sp llvm.Value
		if isI386 {
			setCall.SetInstructionCallConv(llvm.X86StdcallCallConv)
			sp = b.readStackPointer()
		}

		// Call fn(args...)
		fnType := llvm.FunctionType(b.uintptrType, paramTypes, false)
		syscallResult := b.CreateCall(fnType, fnPtr, params, "")
		if isI386 {
			syscallResult.SetInstructionCallConv(llvm.X86StdcallCallConv)
			b.writeStackPointer(sp)
		}

		// err = GetLastError()
		errResult := b.CreateCall(getLastError.GlobalValueType(), getLastError, nil, "err")
		if isI386 {
			errResult.SetInstructionCallConv(llvm.X86StdcallCallConv)
		}
		if b.uintptrType != b.i32 {
			errResult = b.CreateZExt(errResult, b.uintptrType, "err.uintptr")
		}

		// Build {r1, 0, err}
		result := llvm.ConstNull(retType)
		result = b.CreateInsertValue(result, syscallResult, 0, "")
		result = b.CreateInsertValue(result, errResult, 2, "")

		incomingVals = append(incomingVals, result)
		incomingBlocks = append(incomingBlocks, b.Builder.GetInsertBlock())
		b.CreateBr(mergeBB)
	}

	// Panic block for n > maxArgs.
	b.SetInsertPointAtEnd(panicBB)
	b.CreateUnreachable()

	// Merge block: PHI node to select the result.
	b.SetInsertPointAtEnd(mergeBB)
	phi := b.CreatePHI(retType, "syscalln.result")
	phi.AddIncoming(incomingVals, incomingBlocks)
	return phi, nil
}

// createRawSyscallNoError emits instructions for the Linux-specific
// syscall.rawSyscallNoError function.
func (b *builder) createRawSyscallNoError(call *ssa.CallCommon) (llvm.Value, error) {
	syscallResult, err := b.createRawSyscall(call)
	if err != nil {
		return syscallResult, err
	}
	retval := llvm.ConstNull(b.ctx.StructType([]llvm.Type{b.uintptrType, b.uintptrType}, false))
	retval = b.CreateInsertValue(retval, syscallResult, 0, "")
	retval = b.CreateInsertValue(retval, b.uintptrZero, 1, "")
	return retval, nil
}

// Lower a call to internal/abi.FuncPCABI0 on MacOS.
// This function is called like this:
//
//	syscall(abi.FuncPCABI0(libc_mkdir_trampoline), uintptr(unsafe.Pointer(_p0)), uintptr(mode), 0)
//
// So we'll want to return a function pointer (as uintptr) that points to the
// libc function. Specifically, we _don't_ want to point to the trampoline
// function (which is implemented in Go assembly which we can't read), but
// rather to the actually intended function. For this we're going to assume that
// all the functions follow a specific pattern: libc_<functionname>_trampoline.
//
// The return value is the function pointer as an uintptr, or a nil value if
// this isn't possible (and a regular call should be made as fallback).
func (b *builder) createDarwinFuncPCABI0Call(instr *ssa.CallCommon) llvm.Value {
	if b.GOOS != "darwin" {
		// This has only been tested on MacOS (and only seems to be used there).
		return llvm.Value{}
	}

	// Check that it uses a function call like syscall.libc_*_trampoline
	itf := instr.Args[0].(*ssa.MakeInterface)
	calledFn := itf.X.(*ssa.Function)
	if pkgName := calledFn.Pkg.Pkg.Path(); pkgName != "syscall" && pkgName != "internal/syscall/unix" {
		return llvm.Value{}
	}
	if !strings.HasPrefix(calledFn.Name(), "libc_") || !strings.HasSuffix(calledFn.Name(), "_trampoline") {

		return llvm.Value{}
	}

	// Extract the libc function name.
	name := strings.TrimPrefix(strings.TrimSuffix(calledFn.Name(), "_trampoline"), "libc_")
	if wrapper, ok := darwinVariadicImports[name]; ok {
		// A variadic function does not use the standard calling convention.
		// Use its C wrapper. See darwinVariadicImports.
		name = wrapper
	}
	if b.GOARCH == "amd64" {
		if name == "fdopendir" || name == "readdir_r" {
			// Hack to support amd64, which needs the $INODE64 suffix.
			// This is also done in upstream Go:
			// https://github.com/golang/go/commit/096ab3c21b88ccc7d411379d09fe6274e3159467
			name += "$INODE64"
		}
	}

	return b.createDarwinImportedFunctionAddr(name, instr.Pos())
}

// darwinVariadicImports maps each variadic libc import to a fixed-signature C
// wrapper in src/runtime/os_darwin.c. See sys/fcntl.h and sys/ioctl.h.
var darwinVariadicImports = map[string]string{
	"fcntl":  "syscall_libc_fcntl",
	"ioctl":  "syscall_libc_ioctl",
	"open":   "syscall_libc_open",
	"openat": "syscall_libc_openat",
}

// Lower a load from a Darwin libc trampoline address global. Packages such as
// golang.org/x/sys/unix declare globals named libc_*_trampoline_addr and use
// assembly to initialize them to trampolines for symbols imported with
// //go:cgo_import_dynamic. TinyGo cannot compile that assembly, so use the
// imported dylib symbol directly, just like createDarwinFuncPCABI0Call does for
// the standard library's function-based trampoline pattern.
func (b *builder) createDarwinCgoImportDynamicLoad(unop *ssa.UnOp) llvm.Value {
	if b.GOOS != "darwin" {
		return llvm.Value{}
	}

	global, ok := unop.X.(*ssa.Global)
	if !ok {
		return llvm.Value{}
	}
	const suffix = "_trampoline_addr"
	if !strings.HasPrefix(global.Name(), "libc_") || !strings.HasSuffix(global.Name(), suffix) {
		return llvm.Value{}
	}
	// The replacement value is a ptrtoint to uintptr, so only replace loads of
	// uintptr-typed globals; the trampoline address pattern always uses plain
	// uintptr variables. Anything else keeps its normal load.
	if basic, ok := global.Type().(*types.Pointer).Elem().Underlying().(*types.Basic); !ok || basic.Kind() != types.Uintptr {
		return llvm.Value{}
	}

	local := strings.TrimSuffix(global.Name(), suffix)
	remote, ok := b.cgoImportDynamic[local]
	if !ok {
		// Without a directive the global stays zero and the syscall would
		// jump to address zero at run time. Report this at compile time.
		b.addError(unop.Pos(), global.Name()+" has no //go:cgo_import_dynamic directive")
		return llvm.Value{}
	}
	if wrapper, ok := darwinVariadicImports[remote]; ok {
		remote = wrapper
	}

	return b.createDarwinImportedFunctionAddr(remote, unop.Pos())
}

func (b *builder) createDarwinImportedFunctionAddr(name string, pos token.Pos) llvm.Value {
	// The signature does not matter. The declaration is only used for its
	// address, which goes to the syscall implementation as a uintptr.
	llvmFn := b.mod.NamedFunction(name)
	if llvmFn.IsNil() {
		if !b.mod.NamedGlobal(name).IsNil() {
			// AddFunction would silently rename the new declaration.
			b.addError(pos, "cgo_import_dynamic remote symbol "+name+" is already a global variable")
			return llvm.Value{}
		}
		llvmFnType := llvm.FunctionType(b.void, nil, false)
		llvmFn = llvm.AddFunction(b.mod, name, llvmFnType)
	}
	return b.CreatePtrToInt(llvmFn, b.uintptrType, "")
}
