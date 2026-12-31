.section .text.tinygo_scanCurrentStack,"ax",@progbits
.global tinygo_scanCurrentStack
.type tinygo_scanCurrentStack,@function
tinygo_scanCurrentStack:
    // Push the callee-saved registers, so that the scan finds pointers in them.
    movem.l %d2-%d7/%a2-%a6, -(%sp)
    move.l  %sp, %a0
    move.l  %a0, -(%sp)
    jsr     tinygo_scanstack
    lea     (48,%sp), %sp
    rts

.section .text.tinygo_longjmp,"ax",@progbits
.global tinygo_longjmp
.type tinygo_longjmp,@function
tinygo_longjmp:
    move.l  (4,%sp), %a0
    move.l  (8,%a0), %a6                // the frame pointer
    move.l  (4,%a0), %a1                // jumpPC
    move.l  (%a0), %sp                  // jumpSP
    moveq   #1, %d0
    jmp     (%a1)

// The 68000 multiplies 16 bits, and compiler-rt has no 32-bit multiplication.
// LLVM can not assemble mulu.w with a memory operand.
// uint32_t __mulsi3(uint32_t a, uint32_t b)
.section .text.__mulsi3,"ax",@progbits
.global __mulsi3
.type __mulsi3,@function
__mulsi3:
    move.w  (4,%sp), %d0                // high half of a
    .short  0xc0ef, 10                  // mulu.w (10,%sp), %d0, low half of b
    move.w  (6,%sp), %d1                // low half of a
    .short  0xc2ef, 8                   // mulu.w (8,%sp), %d1, high half of b
    add.w   %d1, %d0
    swap    %d0
    clr.w   %d0
    move.w  (6,%sp), %d1
    .short  0xc2ef, 10                  // mulu.w (10,%sp), %d1
    add.l   %d1, %d0
    rts
