// Vector table and level 1 interrupt handler for the ESP8266 (call0 ABI).
// Offsets are the XCHAL_*_VECOFS values in core-isa.h of ESP8266_RTOS_SDK.

#define PS_UM 0x20

    .section .iram.vectors,"ax",@progbits
    .global _vector_table
_vector_table:

    // Debug exception, also the level 2 interrupt vector.
    .org _vector_table + 0x10
_debug_vector:
    j       _debug_vector

    // Not used yet.
    .org _vector_table + 0x20
_nmi_vector:
    rfi     3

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
    j       _handle_exception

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

// Level 1 interrupts run on their own stack, since goroutine stacks are small.
// Interrupts at level 1 stay masked inside, so this frame is never reused early.
    .align 4
_handle_user:
    rsr     a0, EXCCAUSE
    beqi    a0, 4, 1f
    j       _handle_exception
1:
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

// Print the cause and stop, like the default ROM handler did.
    .align 4
_handle_exception:
    l32r    a2, .Lexc_fmt
    rsr     a3, EXCCAUSE
    rsr     a4, EPC1
    rsr     a5, EXCVADDR
    rsr     a6, DEPC
    l32r    a7, .Lets_printf
    callx0  a7
1:
    j       1b

    .section .rodata.esp8266_exc_fmt,"a",@progbits
esp8266_exc_fmt:
    .asciz  "\r\nfatal exception %d: epc1=0x%08x excvaddr=0x%08x depc=0x%08x\r\n"

    .section .bss.esp8266_isr_stack,"aw",@nobits
    .align 16
    .space  1536
_isr_stack_top:
