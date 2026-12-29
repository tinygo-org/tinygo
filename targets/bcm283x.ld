/* BCM2835 and BCM2836, loaded by the U-Boot bootelf command. U-Boot reserves
 * the top of RAM from 0x1ab34000 on the Zero W and 0x39f56000 on the Pi 2B.
 */

OUTPUT_ARCH(arm)
ENTRY(_start)

MEMORY {
    ram : ORIGIN = 0x00008000, LENGTH = 0x1ab2c000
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

        /* System stacks of the other cores. */
        . += DEFINED(__num_stacks) ? (__num_stacks - 1) * __stack_size : 0;
        _stacks_end = .;
    } >ram

    /DISCARD/ :
    {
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
_heap_start = ALIGN(_stacks_end, 16);
_heap_end = _heap_start + __heap_size;
_globals_start = _sdata;
_globals_end = _ebss;

/* bootelf clears .bss and .stack while the ELF file is still at loadaddr. */
ASSERT(_stacks_end <= 0x01000000, "program overlaps the U-Boot loadaddr 0x1000000")
