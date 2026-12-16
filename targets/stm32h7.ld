MEMORY
{
    FLASH_TEXT (rx) : ORIGIN = 0x08000000, LENGTH = 2048K
    RAM (xrw)       : ORIGIN = 0x24000000, LENGTH = 512K
    DTCM (rw)       : ORIGIN = 0x20000000, LENGTH = 128K
    RAM_D2 (rw)     : ORIGIN = 0x30000000, LENGTH = 288K
    RAM_D3 (rw)     : ORIGIN = 0x38000000, LENGTH = 64K
}

_stack_size = 8K;

INCLUDE "targets/arm.ld"

/*
 * DTCM, D2 SRAM (SRAM1 to SRAM3) and D3 SRAM (SRAM4) are extra heap regions,
 * see src/runtime/heap_regions_stm32h7.go. Globals can be placed at the start
 * of each with //go:section .dtcm_bss, .d2_bss or .d3_bss. The runtime zeroes
 * these sections at startup. See the memory map in RM0433, chapter
 * "Memory and bus architecture".
 */
SECTIONS
{
    .dtcm_bss (NOLOAD) :
    {
        . = ALIGN(4);
        _sdtcm_bss = .;
        *(.dtcm_bss .dtcm_bss.*)
        . = ALIGN(4);
        _edtcm_bss = .;
    } >DTCM

    .d2_bss (NOLOAD) :
    {
        . = ALIGN(4);
        _sd2_bss = .;
        *(.d2_bss .d2_bss.*)
        . = ALIGN(4);
        _ed2_bss = .;
    } >RAM_D2

    .d3_bss (NOLOAD) :
    {
        . = ALIGN(4);
        _sd3_bss = .;
        *(.d3_bss .d3_bss.*)
        . = ALIGN(4);
        _ed3_bss = .;
    } >RAM_D3
}

_dtcm_heap_start = _edtcm_bss;
_dtcm_heap_end = ORIGIN(DTCM) + LENGTH(DTCM);
_d2_heap_start = _ed2_bss;
_d2_heap_end = ORIGIN(RAM_D2) + LENGTH(RAM_D2);
_d3_heap_start = _ed3_bss;
_d3_heap_end = ORIGIN(RAM_D3) + LENGTH(RAM_D3);
