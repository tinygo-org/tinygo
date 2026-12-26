// Multicore support code for the BCM2711, BCM2836 and BCM2837.

.arm

// Mark cached memory as inner shareable in the U-Boot translation tables, so
// that caches and exclusive accesses work between cores. Call this in Hyp mode.
// ARM DDI 0487E.a G5.7.4 (long descriptor memory attributes).
.section .text.bcm283x_share_memory, "ax"
.global bcm283x_share_memory
.type   bcm283x_share_memory, %function
bcm283x_share_memory:
    push    {r4, lr}
    mrrc    p15, 4, r0, r1, c2          // HTTBR
    mov     r1, #4                      // level 1 entries, 1 GiB each
1:
    ldr     r2, [r0], #8
    bfc     r2, #0, #12
    mov     r3, #512                    // level 2 entries, 2 MiB each
2:
    ldr     r4, [r2]
    tst     r4, #(7 << 2)               // AttrIndx 0 is device memory
    orrne   r4, r4, #(3 << 8)           // SH
    str     r4, [r2], #8
    subs    r3, r3, #1
    bne     2b
    subs    r1, r1, #1
    bne     1b

    mrc     p15, 4, r0, c2, c0, 2       // HTCR
    orr     r0, r0, #(3 << 12)          // SH0
    mcr     p15, 4, r0, c2, c0, 2
    dsb
    isb
    mcr     p15, 4, r0, c8, c7, 0       // TLBIALLH
    dsb
    isb
    pop     {r4, pc}

// Start cores 1 to 3 with the MMU settings of core 0. r0 is the address of the
// ARM local peripherals.
.section .text.bcm283x_start_cores, "ax"
.global bcm283x_start_cores
.type   bcm283x_start_cores, %function
bcm283x_start_cores:
    push    {r4, r5, r6, lr}
    mov     r5, r0
    bl      bcm283x_share_memory

    // The other cores read core_config with their caches off, so clean it.
    ldr     r0, =core_config
    mrrc    p15, 4, r1, r2, c2          // HTTBR
    mrc     p15, 4, r2, c10, c2, 0      // HMAIR0
    mrc     p15, 4, r3, c2, c0, 2       // HTCR
    mrc     p15, 4, r4, c12, c0, 0      // HVBAR
    mrc     p15, 4, r12, c1, c0, 0      // HSCTLR
    stm     r0, {r1-r4, r12}
    mcr     p15, 0, r0, c7, c14, 1      // DCCIMVAC
    dsb

    // The firmware parks each core until its mailbox 3 holds an address.
    // Quad-A7 control rev 3.4, section 3.3 and chapter 4.
    add     r0, r5, #0x9c               // core 1 mailbox 3 write-set
    ldr     r1, =core_start
    str     r1, [r0]
    str     r1, [r0, #0x10]
    str     r1, [r0, #0x20]
    dsb
    sev
    pop     {r4, r5, r6, pc}

.section .text.core_start, "ax"
.type   core_start, %function
core_start:
    // System stacks grow down from _stack_top, _stack_top + __stack_size, etc.
    mrc     p15, 0, r0, c0, c0, 5       // MPIDR
    and     r0, r0, #3
    ldr     r1, =__stack_size
    ldr     r2, =_stack_top
    mla     r0, r0, r1, r2
    mov     sp, r0

    ldr     r0, =core_config
    ldm     r0, {r1-r4, r12}
    mov     r0, #0
    mcrr    p15, 4, r1, r0, c2          // HTTBR
    mcr     p15, 4, r2, c10, c2, 0      // HMAIR0
    mcr     p15, 4, r3, c2, c0, 2       // HTCR
    mcr     p15, 4, r4, c12, c0, 0      // HVBAR
    mcr     p15, 4, r0, c8, c7, 0       // TLBIALLH
    mcr     p15, 0, r0, c7, c5, 0       // ICIALLU
    dsb
    isb
    mcr     p15, 4, r12, c1, c0, 0      // HSCTLR, enables the MMU and caches
    isb

    // Enable VFP, as in bcm283x.S.
    mrc     p15, 0, r0, c1, c0, 2
    orr     r0, r0, #(0xf << 20)
    mcr     p15, 0, r0, c1, c0, 2
    isb
    mov     r0, #0x40000000
    vmsr    fpexc, r0

    b       tinygo_runSecondaryCore

// In its own cache line.
.section .data.core_config, "aw"
.balign 64
core_config:
    .space  64
