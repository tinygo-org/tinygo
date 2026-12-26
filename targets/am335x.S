// Startup code for the AM335x, called by the U-Boot bootelf command.
//
// bootelf calls _start as a function in SVC mode, with the console UART and
// Timer2 already configured. am335x_return_to_uboot returns to U-Boot.

.section .start, "ax"
.arm
.global _start
.type   _start, %function
_start:
    // bootelf leaves stale lines of the previous program in the I-cache.
    // ARMv7-A ARM B4.2.1.
    mov     r0, #0
    mcr     p15, 0, r0, c7, c5, 0
    mcr     p15, 0, r0, c7, c5, 6
    dsb
    isb

    // Save the U-Boot context on its own stack.
    mrs     r0, cpsr
    mrc     p15, 0, r1, c1, c0, 0
    push    {r0, r1, r4-r11, lr}
    ldr     r0, =am335x_uboot_sp
    str     sp, [r0]

    // U-Boot sets SCTLR.A, but compiled code uses unaligned accesses.
    bic     r1, r1, #2
    mcr     p15, 0, r1, c1, c0, 0
    isb

    // Switch to the program stack.
    ldr     sp, =_stack_top

    // Enable VFP and NEON: full access to cp10 and cp11, then FPEXC.EN.
    // ARMv7-A ARM B4.1.40 (CPACR).
    mrc     p15, 0, r0, c1, c0, 2
    orr     r0, r0, #(0xf << 20)
    mcr     p15, 0, r0, c1, c0, 2
    isb
    mov     r0, #0x40000000
    vmsr    fpexc, r0

    bl      main
    mov     r0, #0
    b       am335x_return_to_uboot

.section .text.am335x_return_to_uboot
.global am335x_return_to_uboot
.type   am335x_return_to_uboot, %function
am335x_return_to_uboot:
    mov     r3, r0
    ldr     r1, =am335x_uboot_sp
    ldr     sp, [r1]
    pop     {r0, r1, r4-r11, lr}
    mcr     p15, 0, r1, c1, c0, 0
    isb
    msr     cpsr_c, r0
    mov     r0, r3
    bx      lr

// In .data, not .bss: preinit zeroes .bss after _start writes this word.
.section .data.am335x_uboot_sp
.align 2
am335x_uboot_sp:
    .word   0
