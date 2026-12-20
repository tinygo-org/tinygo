// Startup code for the BCM2835 and BCM2836, called by the U-Boot bootelf
// command.
//
// bootelf calls _start as a function, in the mode U-Boot runs in, with the
// console UART already configured. _start saves the U-Boot context, switches
// to the program stack and calls main. bcm283x_return_to_uboot restores that
// context and returns to U-Boot.

.section .start, "ax"
.arm
.global _start
.type   _start, %function
_start:
    // bootelf cleans the D-cache but leaves stale lines of the previous
    // program in the I-cache. ARM1176JZF-S TRM 3.2.22, ARMv7-A ARM B4.2.1.
#if __ARM_ARCH >= 7
    mov     r0, #0
    mcr     p15, 0, r0, c7, c5, 0
    mcr     p15, 0, r0, c7, c5, 6
    dsb
    isb
#else
    // Erratum 411920 workaround, as in Linux arch/arm/mm/cache-v6.S.
    mrs     r1, cpsr
    cpsid   if
    mov     r0, #0
    mcr     p15, 0, r0, c7, c5, 0
    mcr     p15, 0, r0, c7, c5, 0
    mcr     p15, 0, r0, c7, c5, 0
    mcr     p15, 0, r0, c7, c5, 0
    msr     cpsr_c, r1
    .rept   11
    nop
    .endr
    mcr     p15, 0, r0, c7, c5, 4
#endif

    // Save the U-Boot context on its own stack.
    mrs     r0, cpsr
    push    {r0, r4-r11, lr}
    ldr     r0, =bcm283x_uboot_sp
    str     sp, [r0]

    // Switch to the program stack.
    ldr     sp, =_stack_top

    // Enable VFP: full access to cp10 and cp11, then FPEXC.EN.
    // ARM1176JZF-S TRM 3.2.27 (CPACR), and 3.2.22 for the prefetch flush.
    // ARMv7-A ARM B4.1.40 (CPACR) needs an ISB instead.
    mrc     p15, 0, r0, c1, c0, 2
    orr     r0, r0, #(0xf << 20)
    mcr     p15, 0, r0, c1, c0, 2
#if __ARM_ARCH >= 7
    isb
#else
    mov     r0, #0
    mcr     p15, 0, r0, c7, c5, 4
#endif
    mov     r0, #0x40000000
    vmsr    fpexc, r0

    bl      main
    mov     r0, #0
    b       bcm283x_return_to_uboot

.section .text.bcm283x_return_to_uboot
.global bcm283x_return_to_uboot
.type   bcm283x_return_to_uboot, %function
bcm283x_return_to_uboot:
    mov     r2, r0
    ldr     r1, =bcm283x_uboot_sp
    ldr     sp, [r1]
    pop     {r0, r4-r11, lr}
    msr     cpsr_c, r0
    mov     r0, r2
    bx      lr

// In .data, not .bss: preinit zeroes .bss after _start writes this word.
.section .data.bcm283x_uboot_sp
.align 2
bcm283x_uboot_sp:
    .word   0
