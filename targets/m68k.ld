/* One segment for everything, because sections can share a page. */
PHDRS
{
    ram PT_LOAD FLAGS(7);
}

SECTIONS
{
    .text :
    {
        _load_start = .;
        KEEP(*(.init))
        *(.text .text.*)
        *(.rodata .rodata.*)
        . = ALIGN(4);
    } >RAM :ram

    .data :
    {
        . = ALIGN(4);
        _sdata = .;
        *(SORT_BY_ALIGNMENT(.data .data.*))
        . = ALIGN(4);
        _edata = .;
        _load_end = .;
    } >RAM :ram

    /* The stack is below .bss, so that an overflow damages code and constants
     * instead of the heap. */
    .stack (NOLOAD) :
    {
        . = ALIGN(16);
        . += _stack_size;
        _stack_top = .;
    } >RAM :ram

    .bss (NOLOAD) :
    {
        . = ALIGN(4);
        _sbss = .;
        *(SORT_BY_ALIGNMENT(.bss .bss.*))
        *(COMMON)
        . = ALIGN(4);
        _ebss = .;
    } >RAM :ram

    /DISCARD/ :
    {
        *(.eh_frame)
    }
}

_globals_start = _sdata;
_globals_end = _ebss;
