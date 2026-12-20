
// Xtensa interrupt/exception vector table for the ESP32-S3.
//
// See Xtensa ISA Reference Manual for details on the vector table layout and exception handling.
// https://www.cadence.com/content/dam/cadence-www/global/en_US/documents/tools/silicon-solutions/compute-ip/isa-summary.pdf
//
// The ESP32-S3 uses an Xtensa LX7 core with the windowed register ABI.
// Interrupt vectors are placed at fixed offsets from the VECBASE special
// register.  We only handle level-1 (user) interrupts for now.
//
// Vector offsets (from ESP32-S3 core-isa.h XCHAL definitions):
//   0x000  Window overflow  4
//   0x040  Window underflow 4
//   0x080  Window overflow  8
//   0x0C0  Window underflow 8
//   0x100  Window overflow  12
//   0x140  Window underflow 12
//   0x180  Level-2 interrupt
//   0x1C0  Level-3 interrupt
//   0x200  Level-4 interrupt
//   0x240  Level-5 interrupt
//   0x280  Debug exception (level-6)
//   0x2C0  NMI (level-7)
//   0x300  Kernel exception
//   0x340  User exception (level-1 interrupt)
//   0x3C0  Double exception

// PS register field definitions.
#define PS_WOE           0x00040000
#define PS_EXCM          0x00000010
#define PS_INTLEVEL_MASK 0x0000000F

// -----------------------------------------------------------------------
// Vector table — must be aligned to 0x400 (1024 bytes).
// -----------------------------------------------------------------------
    .section .text.exception_vectors,"ax"
    .global _vector_table
    .balign 0x400
_vector_table:

// -----------------------------------------------------------------------
// Offset 0x000 — Window overflow 4
// -----------------------------------------------------------------------
    .org _vector_table + 0x000
_window_overflow4:
    s32e    a0, a5, -16
    s32e    a1, a5, -12
    s32e    a2, a5, -8
    s32e    a3, a5, -4
    rfwo

// -----------------------------------------------------------------------
// Offset 0x040 — Window underflow 4
// -----------------------------------------------------------------------
    .org _vector_table + 0x040
_window_underflow4:
    l32e    a0, a5, -16
    l32e    a1, a5, -12
    l32e    a2, a5, -8
    l32e    a3, a5, -4
    rfwu

// -----------------------------------------------------------------------
// Offset 0x080 — Window overflow 8
// -----------------------------------------------------------------------
    .org _vector_table + 0x080
_window_overflow8:
    s32e    a0, a9, -16
    l32e    a0, a1, -12
    s32e    a1, a9, -12
    s32e    a2, a9, -8
    s32e    a3, a9, -4
    s32e    a4, a0, -32
    s32e    a5, a0, -28
    s32e    a6, a0, -24
    s32e    a7, a0, -20
    rfwo

// -----------------------------------------------------------------------
// Offset 0x0C0 — Window underflow 8
// -----------------------------------------------------------------------
    .org _vector_table + 0x0C0
_window_underflow8:
    l32e    a0, a9, -16
    l32e    a1, a9, -12
    l32e    a2, a9, -8
    l32e    a7, a1, -12
    l32e    a3, a9, -4
    l32e    a4, a7, -32
    l32e    a5, a7, -28
    l32e    a6, a7, -24
    l32e    a7, a7, -20
    rfwu

// -----------------------------------------------------------------------
// Offset 0x100 — Window overflow 12
// -----------------------------------------------------------------------
    .org _vector_table + 0x100
_window_overflow12:
    s32e    a0,  a13, -16
    l32e    a0,  a1,  -12
    s32e    a1,  a13, -12
    s32e    a2,  a13, -8
    s32e    a3,  a13, -4
    s32e    a4,  a0,  -48
    s32e    a5,  a0,  -44
    s32e    a6,  a0,  -40
    s32e    a7,  a0,  -36
    s32e    a8,  a0,  -32
    s32e    a9,  a0,  -28
    s32e    a10, a0,  -24
    s32e    a11, a0,  -20
    rfwo

// -----------------------------------------------------------------------
// Offset 0x140 — Window underflow 12
// -----------------------------------------------------------------------
    .org _vector_table + 0x140
_window_underflow12:
    l32e    a0,  a13, -16
    l32e    a1,  a13, -12
    l32e    a2,  a13, -8
    l32e    a11, a1,  -12
    l32e    a3,  a13, -4
    l32e    a4,  a11, -48
    l32e    a5,  a11, -44
    l32e    a6,  a11, -40
    l32e    a7,  a11, -36
    l32e    a8,  a11, -32
    l32e    a9,  a11, -28
    l32e    a10, a11, -24
    l32e    a11, a11, -20
    rfwu

// -----------------------------------------------------------------------
// Offset 0x180 — Level-2 interrupt (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x180
_level2_vector:
    j _level2_vector

// -----------------------------------------------------------------------
// Offset 0x1C0 — Level-3 interrupt (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x1C0
_level3_vector:
    j _level3_vector

// -----------------------------------------------------------------------
// Offset 0x200 — Level-4 interrupt (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x200
_level4_vector:
    j _level4_vector

// -----------------------------------------------------------------------
// Offset 0x240 — Level-5 interrupt (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x240
_level5_vector:
    j _level5_vector

// -----------------------------------------------------------------------
// Offset 0x280 — Debug exception / level-6 (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x280
_debug_vector:
    j _debug_vector

// -----------------------------------------------------------------------
// Offset 0x2C0 — NMI / level-7 (stub — loops forever)
// -----------------------------------------------------------------------
    .org _vector_table + 0x2C0
_nmi_vector:
    j _nmi_vector

// -----------------------------------------------------------------------
// Offset 0x300 — Kernel exception
// Writes EXCCAUSE+EPC1 to RTC STORE regs, then triggers software reset.
// -----------------------------------------------------------------------
    .org _vector_table + 0x300
_kernel_vector:
    j       _handle_kernel_exc     // jump to handler below table

// -----------------------------------------------------------------------
// Offset 0x340 — User exception / level-1 interrupt
//
// Save a0 and jump to the full handler below the vector table.
// -----------------------------------------------------------------------
    .org _vector_table + 0x340
    .global _level1_vector
_level1_vector:
    wsr     a0, EXCSAVE1        // save a0 — only scratch register available
    j       _handle_level1      // jump to full handler (PC-relative, no literal pool)

// -----------------------------------------------------------------------
// Offset 0x3C0 — Double exception
// Diagnostic: write magic to RTC STORE regs, then halt.
// RTC_CNTL_STORE0 = 0x60008050, STORE1 = 0x60008054
// -----------------------------------------------------------------------
    .org _vector_table + 0x3C0
_double_vector:
    // Write 0x55550000 + EXCCAUSE to RTC_CNTL_STORE0 (0x60008050)
    // Build address: 0x60008050 = 6<<28 + 0x4000 + 0x4000 + 0x50
    movi    a0, 6
    slli    a0, a0, 28             // a0 = 0x60000000
    addmi   a0, a0, 0x4000         // a0 = 0x60004000
    addmi   a0, a0, 0x4000         // a0 = 0x60008000
    addi    a0, a0, 0x50           // a0 = 0x60008050
    rsr     a1, EXCCAUSE
    movi    a2, 0x555
    slli    a2, a2, 20             // a2 = 0x55500000
    movi    a3, 5
    slli    a3, a3, 16             // a3 = 0x00050000
    or      a2, a2, a3             // a2 = 0x55550000
    or      a1, a2, a1             // a1 = 0x5555xxxx
    s32i    a1, a0, 0              // STORE0
    rsr     a1, DEPC
    s32i    a1, a0, 4              // STORE1 = DEPC
    rsr     a1, EPC1
    s32i    a1, a0, 8              // STORE2 = EPC1
    // Trigger software system reset (preserves RTC STORE regs).
    // RTC_CNTL_OPTIONS0_REG = 0x60008000, bit 31 = SW_SYS_RST
    addi    a0, a0, -0x50          // a0 = 0x60008000
    l32i    a1, a0, 0
    movi    a2, 1
    slli    a2, a2, 31
    or      a1, a1, a2
    s32i    a1, a0, 0              // trigger reset
1:  j       1b                     // wait for reset

// -----------------------------------------------------------------------
// Level-1 interrupt handler — lives outside the vector table so there
// is no 64-byte size constraint.
//
// Saves the interrupted context on the current stack, clears PS.EXCM
// (so window overflow/underflow work), calls the Go handleInterrupt
// dispatcher, restores context, and returns via rfe.
//
// We call handleInterrupt via callx4 (window rotation by 4).  This is
// required because:
//   - callx0 does not set PS.CALLINC, so the Go function's "entry"
//     instruction would use whatever CALLINC the interrupted code left,
//     causing incorrect window rotation and a garbage stack pointer.
//   - callx0 puts the return address in a0 with the raw PC (0x42xxx for
//     flash), whose top 2 bits (01) cause retw to decrement WindowBase
//     by 1 even though nothing was incremented.
//
// With callx4, CALLINC is explicitly set to 1 and the return address
// in a4 has the top 2 bits set to 01 — matching the window rotation
// that entry performs.  After retw, WindowBase is correctly restored.
// Our a0..a3 (including a1, the frame pointer) are NOT in the callee's
// register window (callee uses physical regs +4..+19), so a1 is
// preserved across the call without needing EXCSAVE1.
// -----------------------------------------------------------------------
// Literal data for l32r (must be at a lower address than the l32r).
    .balign 4
.LhandleInterrupt_addr:
    .long   handleInterrupt
.Luser_exception_addr:
    .long   espradio_user_exception

    // Make espradio_user_exception a weak reference so programs that don't
    // link espradio (e.g. blinky) still build.  The default handler below
    // is used when no strong definition is provided.
    .weak   espradio_user_exception

// -----------------------------------------------------------------------
// Kernel exception handler (out-of-table).
// a3 = EXCCAUSE+1 (set in _kernel_vector stub).
// Blinks GPIO21 a3 times, long pause, repeat forever.
//   1 blink  = cause 0 (Illegal instruction)
//   3 blinks = cause 2 (Instruction fetch error)
//   6 blinks = cause 5 (Alloca / window check in entry)
//  29 blinks = cause 28 (LoadProhibitedCause)
// -----------------------------------------------------------------------
_handle_kernel_exc:
    // Write 0x55560000 + EXCCAUSE to RTC_CNTL_STORE0 (0x60008050)
    movi    a0, 6
    slli    a0, a0, 28
    addmi   a0, a0, 0x4000
    addmi   a0, a0, 0x4000
    addi    a0, a0, 0x50           // a0 = 0x60008050
    rsr     a1, EXCCAUSE
    movi    a2, 0x555
    slli    a2, a2, 20
    movi    a3, 6
    slli    a3, a3, 16
    or      a2, a2, a3             // a2 = 0x55560000
    or      a1, a2, a1
    s32i    a1, a0, 0              // STORE0
    rsr     a1, EPC1
    s32i    a1, a0, 4              // STORE1 = EPC1
    // Trigger software system reset (preserves RTC STORE regs).
    addi    a0, a0, -0x50          // a0 = 0x60008000
    l32i    a1, a0, 0
    movi    a2, 1
    slli    a2, a2, 31
    or      a1, a1, a2
    s32i    a1, a0, 0              // trigger reset
1:  j       1b                     // wait for reset

    .global _handle_level1
_handle_level1:
    // EXCCAUSE 5 (AllocaCause) is a MOVSP window-spill request, not a fault, so
    // it is checked before any state is touched: a0 is still in EXCSAVE1.
    // Xtensa ISA Reference Manual, Table 4-64 "Exception Causes".
    rsr     a0, EXCCAUSE
    bnei    a0, 5, 1f
    j       _xt_alloca_exc
1:
    rsr     a0, EXCSAVE1        // restore a0 clobbered by the EXCCAUSE read

    // --- allocate the exception frame on the interrupted stack ---
    // Layout (offsets from a1 after adjustment):
    //   0: a0   4: a1(orig)  8: a2  12: a3  16: a4  20: a5
    //  24: a6  28: a7  32: a8  36: a9  40: a10 44: a11
    //  48: a12 52: a13 56: a14 60: a15
    //  64: SAR 68: EPC1  72: PS  76: WINDOWBASE  80: WINDOWSTART
    //  84: SCOMPARE1  88: LBEG  92: LEND  96: LCOUNT
    //
    // 128, not the 84 the layout needs: the low 16 bytes are the interruptee's
    // windowed-ABI base save area, as in ESP-IDF's XT_STK_FRMSZ (+0x20).
    // https://github.com/espressif/esp-idf/blob/master/components/xtensa/include/xtensa_context.h
    addi    a0, a1, -128        // a0 = new frame pointer
    s32i    a1, a0, 4           // save original a1 (SP)
    mov     a1, a0              // a1 = frame pointer

    rsr     a0, EXCSAVE1        // recover original a0
    s32i    a0, a1, 0           // save original a0

    // Save general registers a2..a15.
    s32i    a2,  a1, 8
    s32i    a3,  a1, 12
    s32i    a4,  a1, 16
    s32i    a5,  a1, 20
    s32i    a6,  a1, 24
    s32i    a7,  a1, 28
    s32i    a8,  a1, 32
    s32i    a9,  a1, 36
    s32i    a10, a1, 40
    s32i    a11, a1, 44
    s32i    a12, a1, 48
    s32i    a13, a1, 52
    s32i    a14, a1, 56
    s32i    a15, a1, 60

    // Save special registers.
    rsr     a2, SAR
    s32i    a2, a1, 64
    rsr     a2, EPC1
    s32i    a2, a1, 68
    // A handler that uses atomics changes SCOMPARE1, which breaks an
    // interrupted S32C1I. ESP-IDF saves it in xthal_save_extra_nw, see
    // xchal_ncp_store in components/xtensa/esp32s3/include/xtensa/config/tie-asm.h.
    rsr     a2, SCOMPARE1
    s32i    a2, a1, 84

    // A handler with a zero-overhead loop changes the loop registers of the interrupted
    // code. See XT_STK_LBEG in esp-idf components/xtensa/include/xtensa_context.h.
    rsr     a2, LBEG
    s32i    a2, a1, 88
    rsr     a2, LEND
    s32i    a2, a1, 92
    rsr     a2, LCOUNT
    s32i    a2, a1, 96
    movi    a2, 0
    wsr     a2, LCOUNT

    // Clear PS.EXCM (bit 4) so window overflow/underflow exceptions work
    // during the Go call. Set PS.INTLEVEL=1 to prevent re-entry of
    // level-1 interrupts.
    rsr     a2, PS
    s32i    a2, a1, 72          // save PS (with EXCM=1 set by hardware)

    // Captured here, not in the C handler: getting there costs a callx4 and the
    // printfs rotate and spill windows, so they would report their own state.
    rsr     a3, WINDOWBASE
    s32i    a3, a1, 76
    rsr     a3, WINDOWSTART
    s32i    a3, a1, 80

    movi    a3, ~0x1F           // mask: clear INTLEVEL (bits 0-3) + EXCM (bit 4)
    and     a2, a2, a3
    movi    a3, 1               // INTLEVEL = 1
    or      a2, a2, a3
    wsr     a2, PS
    rsync

    // Check if this is an exception (not an interrupt).
    // EXCCAUSE == 4 means level-1 interrupt; anything else is an exception.
    rsr     a2, EXCCAUSE
    movi    a3, 4
    beq     a2, a3, .Lis_interrupt

    // --- It's an exception, not an interrupt ---
    // Call the exception handler: espradio_user_exception(cause, epc, excvaddr, frame)
    // Using callx4 (same convention as handleInterrupt).
    mov     a6, a2              // a6 = EXCCAUSE (will be a2 after window rotate)
    l32i    a7, a1, 68          // a7 = EPC1 (saved earlier)
    rsr     a8, EXCVADDR        // a8 = faulting address
    mov     a9, a1              // a9 = frame pointer (callee a5)
    mov     a5, a1              // callee stack
    l32r    a2, .Luser_exception_addr
    callx4  a2
    // Does not return.

.Lis_interrupt:

    // Call the Go interrupt dispatcher via callx4.
    // callx4 explicitly sets PS.CALLINC=1 and puts the return address
    // (with top 2 bits = 01) in a4.  After entry rotates the window by
    // 4, the callee sees:  a0 = our a4 (return addr), a1 = our a5 - N.
    // We set a5 = our frame pointer so the callee gets a valid stack.
    mov     a5, a1
    l32r    a2, .LhandleInterrupt_addr
    callx4  a2
    // After retw, WindowBase is restored.  a0..a3 are preserved because
    // they are outside the callee's register window.

    // Our a1 is the caller's a5/a9/a13, so a deep handler spilled the caller's
    // a0..a3 below our frame. Move them below the interruptee SP, where the
    // underflow reads them. ESP-IDF spills on entry, see _xt_context_save.
    l32i    a2, a1, 80          // WINDOWSTART on entry
    slli    a3, a2, 16
    or      a2, a2, a3
    rsr     a3, WINDOWBASE
    addi    a3, a3, 13
    ssr     a3
    srl     a2, a2
    extui   a2, a2, 0, 3        // panes WINDOWBASE-3 .. WINDOWBASE-1
    beqz    a2, 1f
    l32i    a3, a1, 4           // interruptee SP
    addi    a4, a1, -16
    addi    a3, a3, -16
    l32i    a5, a4, 0
    s32i    a5, a3, 0
    l32i    a5, a4, 4
    s32i    a5, a3, 4
    l32i    a5, a4, 8
    s32i    a5, a3, 8
    l32i    a5, a4, 12
    s32i    a5, a3, 12
1:

    // --- restore context ---

    // Restore PS (restores EXCM=1).
    l32i    a2, a1, 72
    wsr     a2, PS
    rsync

    // Restore special registers.
    l32i    a2, a1, 64
    wsr     a2, SAR
    l32i    a2, a1, 68
    wsr     a2, EPC1
    l32i    a2, a1, 84
    wsr     a2, SCOMPARE1
    l32i    a2, a1, 88
    wsr     a2, LBEG
    l32i    a2, a1, 92
    wsr     a2, LEND
    l32i    a2, a1, 96
    wsr     a2, LCOUNT

    // Restore general registers a15..a2.
    l32i    a15, a1, 60
    l32i    a14, a1, 56
    l32i    a13, a1, 52
    l32i    a12, a1, 48
    l32i    a11, a1, 44
    l32i    a10, a1, 40
    l32i    a9,  a1, 36
    l32i    a8,  a1, 32
    l32i    a7,  a1, 28
    l32i    a6,  a1, 24
    l32i    a5,  a1, 20
    l32i    a4,  a1, 16
    l32i    a3,  a1, 12
    l32i    a2,  a1, 8

    // Restore a0 and a1 (a1 must be last since it is the frame pointer).
    l32i    a0, a1, 0
    l32i    a1, a1, 4           // restores original SP (deallocates frame)

    rfe

// Alloca (MOVSP) exception: rotate back to the MOVSP window, fix PS.OWB, then
// fall into the matching window underflow handler, which spills and rfwu's back.
// Ported from ESP-IDF _xt_alloca_exc:
// https://github.com/espressif/esp-idf/blob/master/components/xtensa/xtensa_vectors.S
    .balign 4
    .global _xt_alloca_exc
_xt_alloca_exc:
    rsr     a0, WINDOWBASE      // grab WINDOWBASE before rotw changes it
    rotw    -1                  // WINDOWBASE goes to a4, new a0-a3 are scratch
    rsr     a2, PS
    extui   a3, a2, 8, 4        // a3 = PS.OWB  (shift 8, 4 bits)
    xor     a3, a3, a4          // bits that changed from old to current WB
    rsr     a4, EXCSAVE1        // restore the interruptee's a0 (now in a4)
    slli    a3, a3, 8
    xor     a2, a2, a3          // flip those bits in PS.OWB
    wsr     a2, PS              // PS.OWB now matches the new WINDOWBASE
    rsync

    // Dispatch on the call size in bits 31:30 of the interruptee's a0; plain `j`
    // because bbci's 8-bit range cannot reach the underflow vectors.
    // Xtensa ISA Reference Manual, RETW, section 8.3.253, p.565 (a0 encoding).
    bbsi    a4, 31, 1f
    j       _window_underflow4
1:
    rotw    -1                  // interruptee's a0 moves to a8
    bbsi    a8, 30, 2f
    j       _window_underflow8
2:
    rotw    -1
    j       _window_underflow12

// -----------------------------------------------------------------------
// Default weak espradio_user_exception, overridden by espradio's isr.c.
// In flash because an overflowed stack can reach .iram on the data bus (TRM 4.3.2).
// -----------------------------------------------------------------------
    .section .text.espradio_user_exception, "ax"
    .balign 4
.LhandleException_addr:
    .long   handleException
    .weak   espradio_user_exception
    .type   espradio_user_exception, @function
espradio_user_exception:
    entry   a1, 32
    mov     a10, a2
    mov     a11, a3
    mov     a12, a4
    l32r    a8, .LhandleException_addr
    callx8  a8
1:  waiti   0
    j       1b
    .size   espradio_user_exception, . - espradio_user_exception
