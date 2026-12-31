// Start code and system calls for QEMU user mode emulation of Linux/m68k.

.section .init,"ax",@progbits
.global _start
.type _start,@function
_start:
    lea     _stack_top, %sp
    jsr     main

// Define a function for a system call with up to three arguments.
.macro syscall name, number
.section .text.\name,"ax",@progbits
.global \name
.type \name,@function
\name:
    movem.l %d2-%d3, -(%sp)
    move.l  #\number, %d0
    move.l  (12,%sp), %d1
    move.l  (16,%sp), %d2
    move.l  (20,%sp), %d3
    trap    #0
    movem.l (%sp)+, %d2-%d3
    rts
.endm

syscall tinygo_m68k_exit, 1
syscall tinygo_m68k_read, 3
syscall tinygo_m68k_write, 4
syscall tinygo_m68k_nanosleep, 162
syscall tinygo_m68k_poll, 168
syscall tinygo_m68k_clock_gettime, 260
syscall tinygo_m68k_getrandom, 352
