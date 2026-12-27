.syntax unified
.cfi_sections .debug_frame

// This is a convenience function for semihosting support.
// At some point, this should be replaced by inline assembly.
.section .text.SemihostingCall
.global  SemihostingCall
.type    SemihostingCall, %function
SemihostingCall:
    .cfi_startproc
    bkpt 0xab
    bx   lr
    .cfi_endproc
.size SemihostingCall, .-SemihostingCall

// Pass the stacked frame to handleHardFault. EXC_RETURN bit 2 in lr is set for PSP, see ARMv6-M
// DDI 0419E B1.5.8 table B1-5, ARMv7-M DDI 0403E B1.5.8 table B1-8, ARMv8-M DDI 0553A D1.2.77.
.section .text.HardFault_Handler
.global  HardFault_Handler
.type    HardFault_Handler, %function
HardFault_Handler:
    .cfi_startproc
    movs r0, #4
    mov  r1, lr
    tst  r0, r1
    beq  1f
    mrs  r0, psp
    b    2f
1:
    mrs  r0, msp
2:
    bl   handleHardFault
    .cfi_endproc
.size HardFault_Handler, .-HardFault_Handler
