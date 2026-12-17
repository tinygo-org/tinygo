// Vector table and exception handlers for the ESP8266 (call0 ABI).
// Offsets are the XCHAL_*_VECOFS values in core-isa.h of ESP8266_RTOS_SDK.

#define PS_UM   0x20
#define PS_EXCM 0x10

#define EXCCAUSE_LOAD_STORE_ERROR 3
#define EXCCAUSE_LEVEL1_INTERRUPT 4

    .section .iram.vectors,"ax",@progbits
    .global _vector_table
_vector_table:

    // Debug exception, also the level 2 interrupt vector.
    .org _vector_table + 0x10
_debug_vector:
    j       _debug_vector

    .org _vector_table + 0x20
_nmi_vector:
    wsr     a0, EXCSAVE3
    j       _handle_nmi

    .org _vector_table + 0x30
_kernel_vector:
    wsr     a0, EXCSAVE1
    j       _handle_exception

    .org _vector_table + 0x50
_user_vector:
    wsr     a0, EXCSAVE1
    j       _handle_user

    .org _vector_table + 0x70
_double_vector:
    wsr     a0, EXCSAVE1
    j       _handle_double

    .section .iram.text.esp8266_interrupts,"ax",@progbits
    .literal_position
    .align 4
.Lisr_frame:
    .long   _isr_stack_top - 80
.LhandleInterrupt:
    .long   handleInterrupt
.Lets_printf:
    .long   0x400024cc
.Lexc_fmt:
    .long   esp8266_exc_fmt
.Ldouble_fmt:
    .long   esp8266_double_fmt
.Lregs_fmt:
    .long   esp8266_regs_fmt
.Lregs4_fmt:
    .long   esp8266_regs4_fmt
.Lexc_regs:
    .long   esp8266_exc_regs
.Lnmi_depth:
    .long   esp8266_nmi_depth
.Llse_area:
    .long   esp8266_lse_area
.Llse_area_nmi:
    .long   esp8266_lse_area + 68
.Llse_area_nmi2:
    .long   esp8266_lse_area + 136
.Lop_mask:
    .long   0x00f00f
.Lop_l16ui:
    .long   0x001002
.Lop_l16si:
    .long   0x009002
.Lop_s8i:
    .long   0x004002
.Lop_s16i:
    .long   0x005002
.Lnmi_frame:
    .long   _nmi_stack_top - 96
.Lnmi2_frame:
    .long   _nmi2_stack_top - 96
.Ltinygo_nmi_handler:
    .long   tinygo_nmi_handler
.Lnmi_rfi:
    .long   _nmi_rfi
.Lnmi_enable_reg:
    .long   0x3ff00000

    .align 4
_handle_user:
    rsr     a0, EXCCAUSE
    beqi    a0, EXCCAUSE_LEVEL1_INTERRUPT, _handle_level1
    bnei    a0, EXCCAUSE_LOAD_STORE_ERROR, 1f
    j       _handle_load_store
1:
    j       _handle_exception

// Level 1 interrupts run on their own stack, since goroutine stacks are small.
// Interrupts at level 1 stay masked inside, so this frame is never reused early.
    .align 4
_handle_level1:
    l32r    a0, .Lisr_frame
    s32i    a1, a0, 4
    mov     a1, a0
    rsr     a0, EXCSAVE1
    s32i    a0, a1, 0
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
    rsr     a2, SAR
    s32i    a2, a1, 64
    rsr     a2, EPC1
    s32i    a2, a1, 68
    rsr     a2, PS
    s32i    a2, a1, 72

    // Leave exception mode but keep level 1 masked.
    movi    a2, PS_UM | 1
    wsr     a2, PS
    rsync

    l32r    a2, .LhandleInterrupt
    callx0  a2

    l32i    a2, a1, 72
    wsr     a2, PS
    rsync
    l32i    a2, a1, 68
    wsr     a2, EPC1
    l32i    a2, a1, 64
    wsr     a2, SAR
    l32i    a0, a1, 0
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
    l32i    a1, a1, 4
    rfe

// IRAM and flash only allow 32-bit access, so emulate 8 and 16-bit loads and
// stores, like LoadStoreErrorHandler in xtensa_vectors.S of ESP8266_RTOS_SDK.
    .align 4
_handle_load_store:
    // Registers are saved at their number times 4. Each NMI depth gets its own
    // area, since a nested NMI can interrupt this code in the outer one.
    l32r    a0, .Lnmi_depth
    l32i    a0, a0, 0
    beqz    a0, 1f
    bnei    a0, 1, 3f
    l32r    a0, .Llse_area_nmi
    j       2f
3:
    l32r    a0, .Llse_area_nmi2
    j       2f
1:
    l32r    a0, .Llse_area
2:
    s32i    a1, a0, 4
    rsr     a1, EXCSAVE1
    s32i    a1, a0, 0
    s32i    a2, a0, 8
    s32i    a3, a0, 12
    s32i    a4, a0, 16
    s32i    a5, a0, 20
    s32i    a6, a0, 24
    s32i    a7, a0, 28
    s32i    a8, a0, 32
    s32i    a9, a0, 36
    s32i    a10, a0, 40
    s32i    a11, a0, 44
    s32i    a12, a0, 48
    s32i    a13, a0, 52
    s32i    a14, a0, 56
    s32i    a15, a0, 60
    rsr     a2, SAR
    s32i    a2, a0, 64

    // The instruction may be unaligned and in flash.
    rsr     a2, EPC1
    movi    a3, -4
    and     a4, a2, a3
    l32i    a5, a4, 0
    l32i    a6, a4, 4
    ssa8l   a2
    src     a5, a6, a5
    l32r    a6, .Lop_mask
    and     a6, a5, a6
    extui   a7, a5, 4, 4
    addx4   a7, a7, a0

    rsr     a2, EXCVADDR
    and     a4, a2, a3
    l32i    a8, a4, 0

    movi    a9, 0x002
    beq     a6, a9, .Ll8ui
    l32r    a9, .Lop_l16ui
    beq     a6, a9, .Ll16ui
    l32r    a9, .Lop_l16si
    beq     a6, a9, .Ll16si
    l32r    a9, .Lop_s8i
    beq     a6, a9, .Ls8i
    l32r    a9, .Lop_s16i
    beq     a6, a9, .Ls16i
    j       _handle_exception

.Ll8ui:
    ssa8l   a2
    srl     a8, a8
    extui   a8, a8, 0, 8
    s32i    a8, a7, 0
    j       .Llse_done
.Ll16ui:
    ssa8l   a2
    srl     a8, a8
    extui   a8, a8, 0, 16
    s32i    a8, a7, 0
    j       .Llse_done
.Ll16si:
    ssa8l   a2
    srl     a8, a8
    slli    a8, a8, 16
    srai    a8, a8, 16
    s32i    a8, a7, 0
    j       .Llse_done
.Ls8i:
    movi    a9, 0xff
    j       .Lstore
.Ls16i:
    movi    a9, -1
    extui   a9, a9, 0, 16
.Lstore:
    l32i    a10, a7, 0
    and     a10, a10, a9
    extui   a11, a2, 0, 2
    slli    a11, a11, 3
    ssl     a11
    sll     a10, a10
    sll     a9, a9
    movi    a11, -1
    xor     a9, a9, a11
    and     a8, a8, a9
    or      a8, a8, a10
    s32i    a8, a4, 0

.Llse_done:
    rsr     a2, EPC1
    addi    a2, a2, 3
    wsr     a2, EPC1
    l32i    a2, a0, 64
    wsr     a2, SAR
    l32i    a2, a0, 8
    l32i    a3, a0, 12
    l32i    a4, a0, 16
    l32i    a5, a0, 20
    l32i    a6, a0, 24
    l32i    a7, a0, 28
    l32i    a8, a0, 32
    l32i    a9, a0, 36
    l32i    a10, a0, 40
    l32i    a11, a0, 44
    l32i    a12, a0, 48
    l32i    a13, a0, 52
    l32i    a14, a0, 56
    l32i    a15, a0, 60
    l32i    a1, a0, 4
    l32i    a0, a0, 0
    rfe

// The NMI calls tinygo_nmi_handler on its own stack. A nonzero result re-arms
// the NMI at the end, as _xt_nmi in xtensa_vectors.S of ESP8266_RTOS_SDK does.
    .align 4
_handle_nmi:
    // The MAC can raise the NMI again while wDev_ProcessFiq runs, so a nested
    // NMI gets a second frame and stack, as _xt_nmi in the SDK does.
    l32r    a0, .Lnmi_depth
    l32i    a0, a0, 0
    beqz    a0, 1f
    l32r    a0, .Lnmi2_frame
    j       2f
1:
    l32r    a0, .Lnmi_frame
2:
    s32i    a1, a0, 4
    rsr     a1, EXCSAVE3
    s32i    a1, a0, 0
    s32i    a2, a0, 8
    s32i    a3, a0, 12
    s32i    a4, a0, 16
    s32i    a5, a0, 20
    s32i    a6, a0, 24
    s32i    a7, a0, 28
    s32i    a8, a0, 32
    s32i    a9, a0, 36
    s32i    a10, a0, 40
    s32i    a11, a0, 44
    s32i    a12, a0, 48
    s32i    a13, a0, 52
    s32i    a14, a0, 56
    s32i    a15, a0, 60
    rsr     a2, SAR
    s32i    a2, a0, 64
    rsr     a2, EPC1
    s32i    a2, a0, 68
    rsr     a2, EXCCAUSE
    s32i    a2, a0, 72
    rsr     a2, EXCVADDR
    s32i    a2, a0, 76
    rsr     a2, EXCSAVE1
    s32i    a2, a0, 80

    // An NMI that arrives at _nmi_rfi after the re-arm reuses this frame,
    // which still holds the return state of the first NMI.
    rsr     a2, EPC3
    l32r    a3, .Lnmi_rfi
    beq     a2, a3, 1f
    s32i    a2, a0, 84
    rsr     a2, EPS3
    s32i    a2, a0, 88
1:
    mov     a1, a0
    l32r    a2, .Lnmi_depth
    l32i    a3, a2, 0
    addi    a3, a3, 1
    s32i    a3, a2, 0

    // Leave exception mode so the handler can take load/store errors.
    movi    a2, PS_UM | 3
    wsr     a2, PS
    rsync

    l32r    a3, .Ltinygo_nmi_handler
    callx0  a3
    s32i    a2, a1, 92

    movi    a2, PS_UM | PS_EXCM | 3
    wsr     a2, PS
    rsync

    l32r    a2, .Lnmi_depth
    l32i    a3, a2, 0
    addi    a3, a3, -1
    s32i    a3, a2, 0

    l32i    a2, a1, 64
    wsr     a2, SAR
    l32i    a2, a1, 68
    wsr     a2, EPC1
    l32i    a2, a1, 72
    wsr     a2, EXCCAUSE
    l32i    a2, a1, 76
    wsr     a2, EXCVADDR
    l32i    a2, a1, 80
    wsr     a2, EXCSAVE1
    l32i    a2, a1, 84
    wsr     a2, EPC3
    l32i    a2, a1, 88
    wsr     a2, EPS3
    l32i    a0, a1, 0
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

    l32i    a3, a1, 92
    beqz    a3, 2f
    l32r    a2, .Lnmi_enable_reg
    movi    a3, 1
    memw
    s32i    a3, a2, 0
2:
    l32i    a2, a1, 8
    l32i    a3, a1, 12
    l32i    a1, a1, 4
_nmi_rfi:
    rfi     3

// Print the cause and stop, like the default ROM handler did.
    .align 4
_handle_double:
    l32r    a2, .Ldouble_fmt
    j       1f
_handle_exception:
    l32r    a2, .Lexc_fmt
1:
    // Keep the registers of the faulting code for the dump below.
    l32r    a0, .Lexc_regs
    s32i    a1, a0, 4
    s32i    a3, a0, 12
    s32i    a4, a0, 16
    s32i    a5, a0, 20
    s32i    a6, a0, 24
    s32i    a7, a0, 28
    s32i    a8, a0, 32
    s32i    a9, a0, 36
    s32i    a10, a0, 40
    s32i    a11, a0, 44
    s32i    a12, a0, 48
    s32i    a13, a0, 52
    s32i    a14, a0, 56
    s32i    a15, a0, 60
    rsr     a3, EXCCAUSE
    rsr     a4, EPC1
    rsr     a5, EXCVADDR
    rsr     a6, DEPC
    l32r    a12, .Lets_printf
    callx0  a12
    l32r    a2, .Lregs_fmt
    rsr     a3, EXCSAVE1
    mov     a4, a1
    rsr     a5, PS
    callx0  a12
    // a2 is lost, a3 to a15 print four per line.
    l32r    a13, .Lexc_regs
    movi    a14, 3
2:
    l32r    a2, .Lregs4_fmt
    mov     a3, a14
    addx4   a15, a14, a13
    l32i    a4, a15, 0
    l32i    a5, a15, 4
    l32i    a6, a15, 8
    l32i    a7, a15, 12
    callx0  a12
    addi    a14, a14, 4
    blti    a14, 16, 2b
1:
    j       1b

// The WiFi driver replaces this with a handler that runs from IRAM.
    .section .iram.text.tinygo_nmi_handler,"ax",@progbits
    .weak   tinygo_nmi_handler
    .type   tinygo_nmi_handler, %function
    .align 4
tinygo_nmi_handler:
    movi    a2, 0
    ret

    .section .rodata.esp8266_exc_fmt,"a",@progbits
esp8266_exc_fmt:
    .asciz  "\r\nfatal exception %d: epc1=0x%08x excvaddr=0x%08x depc=0x%08x\r\n"
esp8266_double_fmt:
    .asciz  "\r\nfatal double exception %d: epc1=0x%08x excvaddr=0x%08x depc=0x%08x\r\n"
esp8266_regs_fmt:
    .asciz  "a0=0x%08x sp=0x%08x ps=0x%08x\r\n"
esp8266_regs4_fmt:
    .asciz  "a%d: %08x %08x %08x %08x\r\n"

    .section .bss.esp8266_interrupts,"aw",@nobits
    .align 16
    .space  1536
    .global esp8266_nmi_depth
_isr_stack_top:
    .space  1024
_nmi_stack_top:
    .space  768
_nmi2_stack_top:
esp8266_nmi_depth:
    .space  4
esp8266_lse_area:
    .space  68 * 3
esp8266_exc_regs:
    .space  4 * 20
