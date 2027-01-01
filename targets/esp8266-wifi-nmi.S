#if defined(__XTENSA__)
    .section .NMIExceptionVector.text, "ax", @progbits
    .global _NMIExceptionVector
    .type _NMIExceptionVector, @function
_NMIExceptionVector:
    wsr a0, excsave3
    wsr a1, excsave2
    j tinygo_nmi_handler
    .size _NMIExceptionVector, .-_NMIExceptionVector

    .section .iram1.nmi, "ax", @progbits
    .align 4
    .literal_position
    .literal .Lnmi_stack, tinygo_nmi_stack_top
    .literal .Lnmi_flag, NMIIrqIsOn
    .literal .Lnmi_dport, 0x3ff00000
    .literal .Lnmi_inflag, tinygo_wifi_in_nmi
    .global tinygo_nmi_handler
    .type tinygo_nmi_handler, @function
tinygo_nmi_handler:
    l32r a0, .Lnmi_stack
    addi a0, a0, 1920

    s32i a2, a0, 8
    s32i a3, a0, 12
    s32i a4, a0, 16
    s32i a5, a0, 20
    s32i a6, a0, 24
    s32i a7, a0, 28
    s32i a8, a0, 32
    s32i a9, a0, 36
    s32i a10, a0, 40
    s32i a11, a0, 44
    s32i a12, a0, 48
    s32i a13, a0, 52
    s32i a14, a0, 56
    s32i a15, a0, 60

    rsr a1, excsave3
    s32i a1, a0, 0
    rsr a1, excsave2
    s32i a1, a0, 4
    rsr a1, sar
    s32i a1, a0, 64

    rsr a1, ps
    s32i a1, a0, 68
    rsr a1, epc1
    s32i a1, a0, 72
    rsr a1, exccause
    s32i a1, a0, 76
    rsr a1, excvaddr
    s32i a1, a0, 80
    rsr a1, excsave1
    s32i a1, a0, 84
    rsr a1, epc3
    s32i a1, a0, 88
    rsr a1, eps3
    s32i a1, a0, 92

    mov a1, a0
    movi a2, 0x23
    wsr a2, ps
    rsync
    l32r a2, .Lnmi_flag
    movi.n a3, 1
    s8i a3, a2, 0
    l32r a2, .Lnmi_inflag
    movi.n a3, 1
    s32i.n a3, a2, 0
    call0 wDev_ProcessFiq
    l32r a2, .Lnmi_inflag
    movi.n a3, 0
    s32i.n a3, a2, 0
    l32r a2, .Lnmi_flag
    movi.n a3, 0
    s8i a3, a2, 0
    l32r a2, .Lnmi_dport
    movi.n a3, 1
    s32i.n a3, a2, 0

    mov a0, a1
    l32i a2, a0, 72
    wsr a2, epc1
    l32i a2, a0, 76
    wsr a2, exccause
    l32i a2, a0, 80
    wsr a2, excvaddr
    l32i a2, a0, 84
    wsr a2, excsave1
    l32i a2, a0, 88
    wsr a2, epc3
    l32i a2, a0, 92
    wsr a2, eps3
    l32i a2, a0, 64
    wsr a2, sar
    l32i a3, a0, 12
    l32i a4, a0, 16
    l32i a5, a0, 20
    l32i a6, a0, 24
    l32i a7, a0, 28
    l32i a8, a0, 32
    l32i a9, a0, 36
    l32i a10, a0, 40
    l32i a11, a0, 44
    l32i a12, a0, 48
    l32i a13, a0, 52
    l32i a14, a0, 56
    l32i a15, a0, 60
    movi a2, 0x33
    wsr a2, ps
    rsync
    l32i a1, a0, 4
    l32i a2, a0, 8
    l32i a0, a0, 0
    rfi 3
    .size tinygo_nmi_handler, .-tinygo_nmi_handler
#endif
