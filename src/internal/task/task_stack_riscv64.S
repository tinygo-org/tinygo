.section .text.tinygo_startTask,"ax",@progbits
.global  tinygo_startTask
.type    tinygo_startTask, %function
tinygo_startTask:
    .cfi_startproc
    // Small assembly stub for starting a goroutine. This is already run on the
    // new stack, with the callee-saved registers already loaded.
    // Most importantly, s0 contains the pc of the to-be-started function and s1
    // contains the only argument it is given. Multiple arguments are packed
    // into one by storing them in a new allocation.

    // Indicate to the unwinder that there is nothing to unwind, this is the
    // root frame.
    .cfi_undefined ra

    // Set the first argument of the goroutine start wrapper, which contains all
    // the arguments.
    mv    a0, s1

    // Branch to the "goroutine start" function. Use jalr to write the return
    // address to ra so we'll return here after the goroutine exits.
    jalr  s0

    // After return, exit this goroutine. This is a tail call.
    tail  tinygo_task_exit
    .cfi_endproc
.size tinygo_startTask, .-tinygo_startTask


.section .text.tinygo_swapTask,"ax",@progbits
.global  tinygo_swapTask
.type    tinygo_swapTask, %function
tinygo_swapTask:
    // This function gets the following parameters:
    //   a0 = newStack uintptr
    //   a1 = oldStack *uintptr

    // Save all callee-saved registers. The layout must match the
    // calleeSavedRegs struct.
    addi sp, sp, -208
    sd  s0,  0(sp)
    sd  s1,  8(sp)
    sd  s2,  16(sp)
    sd  s3,  24(sp)
    sd  s4,  32(sp)
    sd  s5,  40(sp)
    sd  s6,  48(sp)
    sd  s7,  56(sp)
    sd  s8,  64(sp)
    sd  s9,  72(sp)
    sd  s10, 80(sp)
    sd  s11, 88(sp)
    sd  ra,  96(sp)
    fsd fs0,  104(sp)
    fsd fs1,  112(sp)
    fsd fs2,  120(sp)
    fsd fs3,  128(sp)
    fsd fs4,  136(sp)
    fsd fs5,  144(sp)
    fsd fs6,  152(sp)
    fsd fs7,  160(sp)
    fsd fs8,  168(sp)
    fsd fs9,  176(sp)
    fsd fs10, 184(sp)
    fsd fs11, 192(sp)

    // Save the current stack pointer in oldStack.
    sd sp, 0(a1)

    // Switch to the new stack pointer.
    mv sp, a0

    // Restore all callee-saved registers and return into the new task.
    ld  s0,  0(sp)
    ld  s1,  8(sp)
    ld  s2,  16(sp)
    ld  s3,  24(sp)
    ld  s4,  32(sp)
    ld  s5,  40(sp)
    ld  s6,  48(sp)
    ld  s7,  56(sp)
    ld  s8,  64(sp)
    ld  s9,  72(sp)
    ld  s10, 80(sp)
    ld  s11, 88(sp)
    ld  ra,  96(sp)
    fld fs0,  104(sp)
    fld fs1,  112(sp)
    fld fs2,  120(sp)
    fld fs3,  128(sp)
    fld fs4,  136(sp)
    fld fs5,  144(sp)
    fld fs6,  152(sp)
    fld fs7,  160(sp)
    fld fs8,  168(sp)
    fld fs9,  176(sp)
    fld fs10, 184(sp)
    fld fs11, 192(sp)
    addi sp, sp, 208
    ret
.size tinygo_swapTask, .-tinygo_swapTask
