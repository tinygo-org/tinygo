#if defined(__XTENSA__)
    .section .iram_bss.lse, "aw", @nobits
    .align 16
tinygo_lse_stack:
    .space 32
tinygo_lse_stack_reentry:
    .space 32

    .section .iram_bss.kisr, "aw", @nobits
    .align 16
tinygo_kernel_isr_stack:
    .space 512
tinygo_kernel_isr_stack_top:

    .section .iram1.exceptions, "ax", @progbits
/*************************** LoadStoreError Handler **************************/

            .section .iram1.exceptions,"ax",@progbits

/* Xtensa "Load/Store Exception" handler:
 * Completes L8/L16 load instructions from Instruction address space, for which
 * the architecture only supports 32-bit reads.
 *
 * Called from UserExceptionVector if EXCCAUSE is LoadStoreErrorCause
 *
 * (Fast path (no branches) is for L8UI)
 */
        .literal_position
        .literal .Llse_reg_table, .LSE_reg_table
        .literal .Llse_stack_reentry, tinygo_lse_stack_reentry
        .literal .Llse_nmi_flag, tinygo_wifi_in_nmi
        .literal .Lkisr_stack_top, tinygo_kernel_isr_stack_top
        .literal .Llse_uart0, 0x60000000
        .type   LoadStoreErrorHandler, @function
        .balign 4
LoadStoreErrorHandler:
        rsr     a0,  excsave1                       # restore a0 saved by UserExceptionVector
        wsr     a1,  excsave1                       # save a1 to excsave1, a1 can be used as varalbe
        l32r    a1, .Llse_nmi_flag
        l32i    a1, a1, 0
        bnez    a1, LoadStoreErrorHandler_reentry
        movi    sp, tinygo_lse_stack
        j       LoadStoreErrorHandler_common
LoadStoreErrorHandler_reentry:
        l32r    sp, .Llse_stack_reentry
LoadStoreErrorHandler_common:
        /* Registers are saved in the address corresponding to their register
         * number times 4.  This allows a quick and easy mapping later on when
         * needing to store the value to a particular register number. */

        s32i    a0,  sp,  0
        s32i    a2,  sp,  0x08
        s32i    a3,  sp,  0x0c
        s32i    a4,  sp,  0x10
        rsr     a0,  sar                            # Save SAR in a0 to restore later

        /* Examine the opcode which generated the exception */
        /* Note: Instructions are in this order to avoid pipeline stalls. */
        rsr     a2, epc1
        movi    a3, ~3
        ssa8l   a2                                  # sar is now correct shift for aligned read
        and     a2,  a2,  a3                        # a2 now 4-byte aligned address of instruction
        l32i    a4,  a2,  0
        l32i    a2,  a2,  4
        movi    a3,  0x00700F                       # opcode mask for l8ui/l16si/l16ui
        src     a2,  a2,  a4                        # a2 now instruction that failed
        and     a3,  a2,  a3                        # a3 is masked instruction

        # This is store instruction
        movi   a4, 0x004002
        bne     a3, a4, 1f
        j       .LSE_wrong_opcode
1:

        movi    a4,  0x005002
        bne     a3, a4, 1f
        j       .LSE_wrong_opcode
1:

        bnei    a3,  0x000002,  .LSE_check_l16

        /* Note: At this point, opcode could technically be one of two things:
         *   xx0xx2 (L8UI)
         *   xx8xx2 (Reserved (invalid) opcode)
         * It is assumed that we'll never get to this point from an illegal
         * opcode, so we don't bother to check for that case and presume this
         * is always an L8UI. */

        movi    a4,  ~3
        rsr     a3,  excvaddr                       # read faulting address
        and     a4,  a3,  a4                        # a4 now word aligned read address

        l32i    a4,  a4,  0                         # perform the actual read
        ssa8l   a3                                  # sar is now shift to extract a3's byte
        srl     a3,  a4                             # shift right correct distance
        extui   a4,  a3,  0,  8                     # mask off bits we need for an l8

.LSE_post_fetch:
        /* We jump back here after either the L8UI or the L16*I routines do the
         * necessary work to read the value from memory.
         * At this point, a2 holds the faulting instruction and a4 holds the
         * correctly read value.

         * Restore original SAR value (saved in a0) and update EPC so we'll
         * return back to the instruction following the one we just emulated */

        /* Note: Instructions are in this order to avoid pipeline stalls */
        rsr     a3,  epc1
        wsr     a0,  sar
        addi    a3,  a3,  0x3
        wsr     a3,  epc1

        /* Stupid opcode tricks: The jumptable we use later on needs 16 bytes
         * per entry (so we can avoid a second jump by just doing a RFE inside
         * each entry).  Unfortunately, however, Xtensa doesn't have an addx16
         * operation to make that easy for us.  Luckily, all of the faulting
         * opcodes we're processing are guaranteed to have bit 3 be zero, which
         * means if we just shift the register bits of the opcode down by 3
         * instead of 4, we will get the register number multiplied by 2.  This
         * combined with an addx8 will give us an effective addx16 without
         * needing any extra shift operations. */
        extui   a2,  a2,  3,  5                     # a2 is now destination register 0-15 times 2

        bgei    a2,  10, .LSE_assign_reg            # a5..a15 use jumptable
        bnei    a2, 2, 1f
        j       .LSE_assign_a1
1:              # a1 uses a special routine

        /* We're storing into a0 or a2..a4, which are all saved in our "stack"
         * area.  Calculate the correct address and stick the value in there,
         * then just do our normal restore and RFE (no jumps required, which
         * actually makes a0..a4 substantially faster). */
        addx2   a2,  a2,  sp
        s32i    a4,  a2,  0

        /* Restore all regs and return */
        l32i    a0,  sp,  0
        l32i    a2,  sp,  0x08
        l32i    a3,  sp,  0x0c
        l32i    a4,  sp,  0x10
        rsr     a1,  excsave1                       # restore a1 saved by UserExceptionVector
        rfe

.LSE_assign_reg:
        l32r    a3, .Llse_reg_table
        add     a2, a2, a2
        addi    a2, a2, -20
        add     a3, a3, a2
        l32i    a3, a3, 0
        jx      a3

        .balign 4
.LSE_check_l16:
        /* At this point, a2 contains the opcode, a3 is masked opcode */
        movi    a4,  0x001002                       # l16si or l16ui opcode after masking
        beq     a3, a4, 1f
        j       .LSE_wrong_opcode
1:

        /* Note: At this point, the opcode could be one of two things:
         *   xx1xx2 (L16UI)
         *   xx9xx2 (L16SI)
         * Both of these we can handle. */

        movi    a4,  ~3
        rsr     a3,  excvaddr                       # read faulting address
        and     a4,  a3,  a4                        # a4 now word aligned read address

        l32i    a4,  a4,  0                         # perform the actual read
        ssa8l   a3                                  # sar is now shift to extract a3's bytes
        srl     a3,  a4                             # shift right correct distance
        extui   a4,  a3,  0, 16                     # mask off bits we need for an l16

        bbci    a2,  15,  .LSE_post_fetch           # Not a signed op
        bbci    a4,  15,  .LSE_post_fetch           # Value does not need sign-extension

        movi    a3, 0xFFFF0000
        or      a4,  a3,  a4                        # set 32-bit sign bits
        j       .LSE_post_fetch

        .balign 4
.LSE_check_s8i_store:
        s32i    a5,  sp,  0x14
        s32i    a6,  sp,  0x18
        movi    a5,0xff
        j       .LSE_check_store

.LSE_check_s16i_store:
        s32i    a5,  sp,  0x14
        s32i    a6,  sp,  0x18
        movi    a5,  0xffff
        j       .LSE_check_store

.LSE_check_store:
        movi    a4, ~3
        rsr     a3, excvaddr                        # write faulting address
        and     a4, a3, a4                          # a4 now word aligned write address
        ssa8l   a3
        l32i    a3,  a4,  0                         # perform the actual read

        mov     a4,  a5
        sll     a4,  a4
        movi    a6,  -1
        xor     a4,  a6,  a4
        and     a3,  a3,  a4

        movi    a4,  ~3
        rsr     a6,  excvaddr                       # write faulting address
        and     a4,  a6, a4                         # a4 now word aligned write address

        extui   a2,  a2,  4,  4                     # a2 is now destination register 0-15 times 2

        bgei    a2,  7,   .LSE_big_reg
        movi    a6,  4
        mull    a6,  a2,  a6
        add     a2,  a6,  sp
        l32i    a2,  a2,  0
        j       .Write_data

.LSE_big_reg:
        movi    a6,  7
        sub     a2,  a2,  a6
        movi    a6,  8
        mull    a2,  a2,  a6

        movi    a6,.LSE_big_reg_table
        add     a2,  a2,  a6
        jx      a2

.balign 4
.LSE_big_reg_table:
        mov     a2,  a7
        j       .Write_data
        mov     a2,  a8
        j       .Write_data
        mov     a2,  a9
        j       .Write_data
        mov     a2,  a10
        j       .Write_data
        mov     a2,  a11
        j       .Write_data
        mov     a2,  a12
        j       .Write_data
        mov     a2,  a13
        j       .Write_data
        mov     a2,  a14
        j       .Write_data
        mov     a2,  a15
        j       .Write_data

.Write_data:
        and     a2,  a2,  a5
        sll     a2,  a2
        or      a3,  a3,  a2

        s32i    a3,  a4,  0

        rsr     a3,  epc1
        wsr     a0,  sar
        addi    a3,  a3,  0x3
        wsr     a3,  epc1

        /* Restore all regs and return */
        l32i    a0,  sp,  0
        l32i    a2,  sp,  0x08
        l32i    a3,  sp,  0x0c
        l32i    a4,  sp,  0x10
        l32i    a5,  sp,  0x14
        l32i    a6,  sp,  0x18
        rsr     a1,  excsave1    # restore a1 saved by UserExceptionVector
        rfe
.LSE_wrong_opcode:
        /* If we got here it's not an opcode we can try to fix, so bomb out.
         * Restore registers so any dump the fatal exception routine produces
         * will have correct values */
        wsr     a0,  sar
        l32i    a0,  sp,  0
        l32i    a2,  sp,  0x08
        l32i    a3,  sp,  0x0c
        l32i    a4,  sp,  0x10
        rsr     a1, excsave1
        l32r    a0, .Llse_uart0
        movi.n  a3, 87
        s32i.n  a3, a0, 0
        1:      j       1b

        .balign 4
.LSE_assign_a1:
        /* a1 is saved in excsave1, so just update that with the value, */
        s32i    a4,  sp,  0x04
        /* Then restore all regs and return */
        l32i    a0,  sp,  0
        l32i    a2,  sp,  0x08
        l32i    a3,  sp,  0x0c
        l32i    a4,  sp,  0x10
        l32i    a1,  sp,  0x04
        rfe

        .balign 4
.LSE_jumptable:
.LSE_set_a5:
        mov a5,a4
        j .LSE_return_regs
.LSE_set_a6:
        mov a6,a4
        j .LSE_return_regs
.LSE_set_a7:
        mov a7,a4
        j .LSE_return_regs
.LSE_set_a8:
        mov a8,a4
        j .LSE_return_regs
.LSE_set_a9:
        mov a9,a4
        j .LSE_return_regs
.LSE_set_a10:
        mov a10,a4
        j .LSE_return_regs
.LSE_set_a11:
        mov a11,a4
        j .LSE_return_regs
.LSE_set_a12:
        mov a12,a4
        j .LSE_return_regs
.LSE_set_a13:
        mov a13,a4
        j .LSE_return_regs
.LSE_set_a14:
        mov a14,a4
        j .LSE_return_regs
.LSE_set_a15:
        mov a15,a4
.LSE_return_regs:
        l32i a0,sp,0
        l32i a2,sp,8
        l32i a3,sp,12
        l32i a4,sp,16
        rsr a1,excsave1
        rfe
        .balign 4
.LSE_reg_table:
        .word .LSE_set_a5
        .word .LSE_set_a6
        .word .LSE_set_a7
        .word .LSE_set_a8
        .word .LSE_set_a9
        .word .LSE_set_a10
        .word .LSE_set_a11
        .word .LSE_set_a12
        .word .LSE_set_a13
        .word .LSE_set_a14
        .word .LSE_set_a15

    .align 4
    .type tinygo_user_exc, @function
tinygo_user_exc:
    rsr     a0, exccause
    bnei    a0, 3, 1f
    j       LoadStoreErrorHandler
1:
    j       1b
    .size tinygo_user_exc, .-tinygo_user_exc

    .section .KernelExceptionVector.text, "ax", @progbits
    .global _KernelExceptionVector
    .type _KernelExceptionVector, @function
    .align 4
_KernelExceptionVector:
    j tinygo_kernel_handler
    .size _KernelExceptionVector, .-_KernelExceptionVector

    .section .iram1.exceptions, "ax", @progbits
    .align 4
    .type tinygo_kernel_handler, @function
tinygo_kernel_handler:
    wsr     a1, excsave2
    l32r    a1, .Lkisr_stack_top
    s32i    a0, a1, 0
    rsr     a0, excsave2
    s32i    a0, a1, 4
    s32i    a2, a1, 8
    s32i    a3, a1, 12
    s32i    a4, a1, 16
    s32i    a5, a1, 20
    s32i    a6, a1, 24
    s32i    a7, a1, 28
    s32i    a8, a1, 32
    s32i    a9, a1, 36
    s32i    a10, a1, 40
    s32i    a11, a1, 44
    s32i    a12, a1, 48
    s32i    a13, a1, 52
    s32i    a14, a1, 56
    s32i    a15, a1, 60
    rsr     a0, sar
    s32i    a0, a1, 64
    call0   _xt_isr_handler
    l32i    a2, a1, 64
    wsr     a2, sar
    l32i    a2, a1, 8
    l32i    a3, a1, 12
    l32i    a4, a1, 16
    l32i    a5, a1, 20
    l32i    a6, a1, 24
    l32i    a7, a1, 28
    l32i    a8, a1, 32
    l32i    a9, a1, 36
    l32i    a10, a1, 40
    l32i    a11, a1, 44
    l32i    a12, a1, 48
    l32i    a13, a1, 52
    l32i    a14, a1, 56
    l32i    a15, a1, 60
    l32i    a0, a1, 0
    l32i    a1, a1, 4
    rfe
    .size tinygo_kernel_handler, .-tinygo_kernel_handler

    .section .UserExceptionVector.text, "ax", @progbits
    .global _UserExceptionVector
    .type _UserExceptionVector, @function
    .align 4
    .literal_position
_UserExceptionVector:
    wsr     a0, excsave1
    wsr     a1, excsave2
    call0   tinygo_user_exc
    .size _UserExceptionVector, .-_UserExceptionVector
#endif
