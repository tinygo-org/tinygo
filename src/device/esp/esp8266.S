// Attach the SPI flash, which the ROM skips in UART boot, then map the first MB at 0x40200000.
// A 16KB cache leaves 48KB of IRAM, the SOC_IRAM_SIZE default of ESP8266_RTOS_SDK.
// No SPIReadModeCnfig, it writes the flash status register (W25Q32 datasheet, tW). See eagle.rom.addr.v6.ld.
.section .iram.text.call_start,"ax",@progbits
.literal_position
.align 4
.LSelectSpiFunction:
    .long 0x40003f58
.LCache_Read_Enable:
    .long 0x40004678
.Lmain:
    .long main

.global call_start
.type call_start, %function
.align 4
call_start:
    movi.n a2, 0
    l32r   a5, .LSelectSpiFunction
    callx0 a5
    movi.n a2, 0
    movi.n a3, 0
    movi.n a4, 0
    l32r   a5, .LCache_Read_Enable
    callx0 a5
    l32r   a5, .Lmain
    callx0 a5
1:
    j 1b
.size call_start, .-call_start

.section .text.tinygo_scanCurrentStack,"ax",@progbits
.literal_position
.align 4
.Ltinygo_scanstack:
    .long tinygo_scanstack

.global tinygo_scanCurrentStack
.type tinygo_scanCurrentStack, %function
.align 4
tinygo_scanCurrentStack:
    // Push the callee-saved registers of the call0 ABI so the GC sees them.
    addi    sp,  sp, -32
    s32i.n  a0,  sp, 0
    s32i.n  a12, sp, 4
    s32i.n  a13, sp, 8
    s32i.n  a14, sp, 12
    s32i.n  a15, sp, 16

    mov.n   a2,  sp
    l32r    a3,  .Ltinygo_scanstack
    callx0  a3

    l32i.n  a0,  sp, 0
    addi    sp,  sp, 32
    ret.n
.size tinygo_scanCurrentStack, .-tinygo_scanCurrentStack

