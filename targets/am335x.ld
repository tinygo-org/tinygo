/* AM335x, loaded by the U-Boot bootelf command. U-Boot 2027.01 reserves the top
 * of the 512 MB RAM of the BeagleBone Black from 0x9be53d00.
 */

OUTPUT_ARCH(arm)
ENTRY(_start)

MEMORY {
    ram : ORIGIN = 0x80008000, LENGTH = 0x1bdf8000
}

__stack_size = 64K;
__heap_size = 64M;

SECTIONS
{
    .text :
    {
        KEEP(*(.start))
        *(.text)
        *(.text.*)
        . = ALIGN(4);
    } >ram

    .rodata :
    {
        . = ALIGN(4);
        *(.rodata)
        *(.rodata.*)
        . = ALIGN(4);
    } >ram

    /* bootelf writes the image directly into RAM, so .data needs no copy. */
    .data :
    {
        . = ALIGN(4);
        _sdata = .;
        *(SORT_BY_ALIGNMENT(.data .data.*))
        . = ALIGN(4);
        _edata = .;
    } >ram

    /* The heap starts after .stack, so no section may follow it. */
    .got :
    {
        *(.got)
        *(.got.plt)
    } >ram

    .bss (NOLOAD) :
    {
        . = ALIGN(4);
        _sbss = .;
        *(SORT_BY_ALIGNMENT(.bss .bss.*))
        *(COMMON)
        . = ALIGN(4);
        _ebss = .;
    } >ram

    .stack (NOLOAD) :
    {
        . = ALIGN(16);
        . += __stack_size;
        _stack_top = .;
    } >ram

    /DISCARD/ :
    {
        *(.eh_frame)
        *(.dynstr*)
        *(.dynamic*)
        *(.plt*)
        *(.interp*)
        *(.gnu*)
        *(.note*)
        *(.ARM.exidx)
        *(.ARM.exidx.*)
    }
}

/* For the memory allocator. */
_heap_start = ALIGN(_stack_top, 16);
_heap_end = _heap_start + __heap_size;
_globals_start = _sdata;
_globals_end = _ebss;

/* bootelf clears .bss and .stack while the ELF file is still at loadaddr. */
ASSERT(_stack_top <= 0x82000000, "program overlaps the U-Boot loadaddr 0x82000000")
