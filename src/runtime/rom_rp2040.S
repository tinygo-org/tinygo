// "Bootrom Functions", https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf#section_bootrom
// pico-sdk resolves these functions the same way, in pico_mem_ops and pico_bit_ops.

.syntax unified
.cfi_sections .debug_frame

// Holds the code of each function until tinygo_rp2040_init_rom replaces it
// with the address.
.section .data.rom_funcs,"aw",%progbits
.balign 4
rom_funcs:
    .ascii "L3\0\0" // clz32
    .ascii "MS\0\0" // memset
    .ascii "MC\0\0" // memcpy

.equ CLZ32,  0
.equ MEMSET, 4
.equ MEMCPY, 8

.macro rom_jump offset
    ldr  r3, =rom_funcs
    ldr  r3, [r3, #\offset]
    bx   r3
.endm

.macro func name
    .global \name
    .type   \name, %function
    \name:
.endm

.section .text.tinygo_rp2040_init_rom,"ax",%progbits
.balign 4
func tinygo_rp2040_init_rom
    .cfi_startproc
    push {r4-r7, lr}
    .cfi_def_cfa_offset 5*4
    ldr  r4, =rom_funcs
    movs r5, #0x14
    ldrh r6, [r5, #4] // rom_table_lookup
    ldrh r5, [r5]     // rom_func_table
    movs r7, #3
1:
    mov  r0, r5
    ldr  r1, [r4]
    blx  r6
    stm  r4!, {r0}
    subs r7, #1
    bne  1b
    pop  {r4-r7, pc}
    .cfi_endproc
.size tinygo_rp2040_init_rom, .-tinygo_rp2040_init_rom

.section .text.__clzsi2,"ax",%progbits
.balign 4
func __clzsi2
    .cfi_startproc
    rom_jump CLZ32
    .cfi_endproc
.size __clzsi2, .-__clzsi2

// The ROM functions below push up to 3 registers.

.section .text.memset,"ax",%progbits
.balign 4
func __aeabi_memclr
func __aeabi_memclr4
func __aeabi_memclr8
    .cfi_startproc
    movs r2, #0
func __aeabi_memset
func __aeabi_memset4
func __aeabi_memset8
    mov  r3, r1
    mov  r1, r2
    mov  r2, r3
func memset
    .cfi_def_cfa_offset 3*4
    rom_jump MEMSET
    .cfi_endproc
.size __aeabi_memclr, .-__aeabi_memclr
.size __aeabi_memclr4, .-__aeabi_memclr4
.size __aeabi_memclr8, .-__aeabi_memclr8
.size __aeabi_memset, .-__aeabi_memset
.size __aeabi_memset4, .-__aeabi_memset4
.size __aeabi_memset8, .-__aeabi_memset8
.size memset, .-memset

.section .text.memcpy,"ax",%progbits
.balign 4
func memcpy
func __aeabi_memcpy
func __aeabi_memcpy4
func __aeabi_memcpy8
    .cfi_startproc
    .cfi_def_cfa_offset 3*4
    rom_jump MEMCPY
    .cfi_endproc
.size memcpy, .-memcpy
.size __aeabi_memcpy, .-__aeabi_memcpy
.size __aeabi_memcpy4, .-__aeabi_memcpy4
.size __aeabi_memcpy8, .-__aeabi_memcpy8
