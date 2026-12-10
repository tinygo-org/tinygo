//go:build tinygo

#if __riscv_xlen == 64
#define REGSIZE 8
#define SREG sd
#define LREG ld
#else
#define REGSIZE 4
#define SREG sw
#define LREG lw
#endif

// Only generate .debug_frame, don't generate .eh_frame.
.cfi_sections .debug_frame

.section .text.tinygo_startTask
.global  tinygo_startTask
.type    tinygo_startTask, %function
tinygo_startTask:
    .cfi_startproc
    // This is the root frame, there is nothing to unwind.
    .cfi_undefined ra

    // Small assembly stub for starting a goroutine. This is already run on the
    // new stack, with the callee-saved registers already loaded.
    // Most importantly, s0 contains the pc of the to-be-started function and s1
    // contains the only argument it is given. Multiple arguments are packed
    // into one by storing them in a new allocation.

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

.section .text.tinygo_swapTaskRISC
.global  tinygo_swapTaskRISC
.type    tinygo_swapTaskRISC, %function
tinygo_swapTaskRISC:
.global  tinygo_swapTask
.type    tinygo_swapTask, %function
.set     tinygo_swapTask, tinygo_swapTaskRISC
    .cfi_startproc

    // This function gets the following parameters:
    //   a0 = newStack uintptr
    //   a1 = oldStack *uintptr
    //   a2 = stack pointer to clear after switching, or nil

    // Keep the prior hart state in t0. It is not part of the task context.
    csrrci t0, mstatus, 8

    // Push all callee-saved registers.
    addi sp, sp, -13*REGSIZE
    .cfi_def_cfa_offset 13*REGSIZE
    SREG ra,  12*REGSIZE(sp)
    SREG s11, 11*REGSIZE(sp)
    SREG s10, 10*REGSIZE(sp)
    SREG s9,   9*REGSIZE(sp)
    SREG s8,   8*REGSIZE(sp)
    SREG s7,   7*REGSIZE(sp)
    SREG s6,   6*REGSIZE(sp)
    SREG s5,   5*REGSIZE(sp)
    SREG s4,   4*REGSIZE(sp)
    SREG s3,   3*REGSIZE(sp)
    SREG s2,   2*REGSIZE(sp)
    SREG s1,   1*REGSIZE(sp)
    SREG s0,   0*REGSIZE(sp)

    // Save the current stack pointer in oldStack.
    SREG sp,  0(a1)

    // Switch to the new stack pointer.
    mv sp,  a0

    // Clear the saved system stack only after switching back to it.
    beqz a2, 1f
    SREG zero, 0(a2)
1:

    // Pop all saved registers from this new stack.
    LREG ra,  12*REGSIZE(sp)
    LREG s11, 11*REGSIZE(sp)
    LREG s10, 10*REGSIZE(sp)
    LREG s9,   9*REGSIZE(sp)
    LREG s8,   8*REGSIZE(sp)
    LREG s7,   7*REGSIZE(sp)
    LREG s6,   6*REGSIZE(sp)
    LREG s5,   5*REGSIZE(sp)
    LREG s4,   4*REGSIZE(sp)
    LREG s3,   3*REGSIZE(sp)
    LREG s2,   2*REGSIZE(sp)
    LREG s1,   1*REGSIZE(sp)
    LREG s0,   0*REGSIZE(sp)
    addi sp, sp, 13*REGSIZE
    .cfi_def_cfa_offset 0

    // Restore the interrupt-enable state.
    andi t0, t0, 8
    beqz t0, 2f
    csrsi mstatus, 8
2:

    // Return into the task.
    ret
    .cfi_endproc
.size tinygo_swapTaskRISC, .-tinygo_swapTaskRISC
.size tinygo_swapTask, .-tinygo_swapTaskRISC
