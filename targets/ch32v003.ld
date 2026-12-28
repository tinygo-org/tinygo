MEMORY
{
    FLASH_TEXT (rw) : ORIGIN = 0x00000000, LENGTH = 16K
    RAM (xrw)       : ORIGIN = 0x20000000, LENGTH = 2K
}

_stack_size = 1K;

SECTIONS
{
    /* mtvec must be aligned to 1024 bytes. */
    .vectors : ALIGN(1024)
    {
        KEEP(*(.vectors))
    } >FLASH_TEXT
}

INCLUDE "targets/riscv.ld"
