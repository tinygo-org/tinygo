// Integer division with the SIO hardware divider, RP2040 datasheet section 2.3.1.5.
// Each core has its own divider.

.syntax unified
.cfi_sections .debug_frame

#define DIV_UDIVIDEND 0x60
#define DIV_UDIVISOR  0x64
#define DIV_SDIVIDEND 0x68
#define DIV_SDIVISOR  0x6c
#define DIV_QUOTIENT  0x70
#define DIV_REMAINDER 0x74
#define DIV_CSR       0x78

// The DIRTY flag is set when this call interrupts another division. That
// division continues after the interrupt, so restore its state.
.macro divide dividend, divisor
    .cfi_startproc
    movs r2, #0xd0 // SIO_BASE
    lsls r2, r2, #24
    ldr  r3, [r2, #DIV_CSR]
    lsrs r3, r3, #2 // DIRTY to carry
    bcs  2f
1:
    str  r0, [r2, #\dividend]
    str  r1, [r2, #\divisor]
    // The result is ready after 8 cycles.
    .rept 4
    b    9f
9:
    .endr
    ldr  r1, [r2, #DIV_REMAINDER]
    ldr  r0, [r2, #DIV_QUOTIENT] // clears DIRTY, must be last
    bx   lr
2:
    push {r4-r7, lr}
    .cfi_def_cfa_offset 5*4
    ldr  r4, [r2, #DIV_UDIVIDEND]
    ldr  r5, [r2, #DIV_UDIVISOR]
    ldr  r7, [r2, #DIV_REMAINDER]
    ldr  r6, [r2, #DIV_QUOTIENT]
    bl   1b
    str  r4, [r2, #DIV_UDIVIDEND]
    str  r5, [r2, #DIV_UDIVISOR]
    str  r7, [r2, #DIV_REMAINDER]
    str  r6, [r2, #DIV_QUOTIENT]
    pop  {r4-r7, pc}
    .cfi_endproc
.endm

.macro func name
    .global \name
    .type   \name, %function
    \name:
.endm

.section .text.__aeabi_uidivmod
func __aeabi_uidivmod
func __aeabi_uidiv
func __udivsi3
    divide DIV_UDIVIDEND, DIV_UDIVISOR
.size __aeabi_uidivmod, .-__aeabi_uidivmod
.size __aeabi_uidiv, .-__aeabi_uidiv
.size __udivsi3, .-__udivsi3

.section .text.__aeabi_idivmod
func __aeabi_idivmod
func __aeabi_idiv
func __divsi3
    divide DIV_SDIVIDEND, DIV_SDIVISOR
.size __aeabi_idivmod, .-__aeabi_idivmod
.size __aeabi_idiv, .-__aeabi_idiv
.size __divsi3, .-__divsi3
