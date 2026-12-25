// Multicore support code for the BCM2837.

.arm

// Mark cached memory as inner shareable in the U-Boot translation tables, so
// that caches and exclusive accesses work between cores. Call this in Hyp mode.
// ARM DDI 0487E.a G5.7.4 (long descriptor memory attributes).
.section .text.bcm2837_share_memory, "ax"
.global bcm2837_share_memory
.type   bcm2837_share_memory, %function
bcm2837_share_memory:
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
