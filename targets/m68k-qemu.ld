MEMORY
{
    RAM (rwx) : ORIGIN = 0x80000000, LENGTH = 100M
}

_stack_size = 16K;

INCLUDE "targets/m68k.ld"

SECTIONS
{
    /* A section, so that the user mode loader maps the memory. */
    .heap (NOLOAD) :
    {
        . = ALIGN(16);
        _heap_start = .;
        . = ORIGIN(RAM) + LENGTH(RAM);
        _heap_end = .;
    } >RAM :ram
}
