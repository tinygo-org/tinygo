/* Linker script for the ESP8266 */

MEMORY
{
    /* Data RAM. Allows byte access. */
    DRAM  (rw) : ORIGIN = 0x3FFE8000, LENGTH = 80K
    /* Instruction RAM. */
    IRAM  (x)  : ORIGIN = 0x40100000, LENGTH = 48K
    /* First MB of flash, mapped by Cache_Read_Enable(0, 0, 0). The image puts
     * this at flash offset 0x10000, like the eagle.irom0text.bin of the SDK. */
    IROM  (rx) : ORIGIN = 0x40210000, LENGTH = 1M - 64K
}

/* The entry point. It is set in the image flashed to the chip, so must be
 * defined.
 */
ENTRY(call_start)

SECTIONS
{
    /* Mutable global variables.
     */
    .data : ALIGN(4)
    {
        _sdata = ABSOLUTE(.);
        *(.data)
        *(.data.*)
    } >DRAM

    /* Constant global variables of C code. They stay in RAM because the WiFi
     * libraries read them while the flash cache is off.
     */
    .rodata : ALIGN(4)
    {
        *(EXCLUDE_FILE(*main.o) .rodata EXCLUDE_FILE(*main.o) .rodata.*)
        *(.rodata2 .rodata2.*)
    } >DRAM

    /* Global variables that are mutable and zero-initialized.
     */
    .bss (NOLOAD) : ALIGN(4)
    {
        . = ALIGN (4);
        _sbss = ABSOLUTE(.);
        *(.bss)
        *(.bss.*)
        *(COMMON)
        . = ALIGN (4);
        _ebss = ABSOLUTE(.);
    } >DRAM

    /* Code that must run before the flash cache is on, or while it is off.
     * Literals stay next to their code so l32r can reach them.
     */
    .iram.text : ALIGN(4)
    {
        /* VECBASE points here, the start of IRAM is suitably aligned. */
        KEEP(*(.iram.vectors))
        *(.iram.literal .iram.text)
        *(.iram.literal.* .iram.text.*)
        *(.iram1 .iram1.* .wifi0iram .wifi0iram.*)
        /* The PHY changes clocks and turns the cache off while it runs, so
         * ESP8266_RTOS_SDK keeps libphy in IRAM, see linker.lf of the SDK. */
        *libphy.a:*(.literal .text .literal.* .text.* .literal2 .text2 .literal2.* .text2.*)
    } >IRAM

    /* All other code runs from flash.
     */
    .text : ALIGN(4)
    {
        *(.literal .text)
        *(.literal.* .text.*)
        *(.literal2 .text2 .literal2.* .text2.*)
    } >IROM

    /* Constant global variables of Go code, compiled into main.o. The exception
     * handler emulates the 8 and 16 bit loads that flash does not allow.
     */
    .irom.rodata : ALIGN(4)
    {
        *main.o(.rodata .rodata.*)
    } >IROM
}

_heap_start = _ebss;
_heap_end = ORIGIN(DRAM) + LENGTH(DRAM);

/* It appears that the stack is set to 0x3ffffff0 when main is called.
 * Be conservative and scan all the way up to the end of the RAM.
 */
_stack_top = 0x40000000;

/* Functions normally provided by a libc.
 * Source:
 * https://github.com/espressif/ESP8266_NONOS_SDK/blob/master/ld/eagle.rom.addr.v6.ld
 */
memcpy  = 0x4000df48;
memmove = 0x4000e04c;
memset  = 0x4000e190;

/* Compiler runtime functions provided by the ROM.
 * Source:
 * https://github.com/espressif/ESP8266_NONOS_SDK/blob/master/ld/eagle.rom.addr.v6.ld
 */
__adddf3      = 0x4000c538;
__addsf3      = 0x4000c180;
__divdf3      = 0x4000cb94;
__divdi3      = 0x4000ce60;
__divsi3      = 0x4000dc88;
__extendsfdf2 = 0x4000cdfc;
__fixdfsi     = 0x4000ccb8;
__fixunsdfsi  = 0x4000cd00;
__fixunssfsi  = 0x4000c4c4;
__floatsidf   = 0x4000e2f0;
__floatsisf   = 0x4000e2ac;
__floatunsidf = 0x4000e2e8;
__floatunsisf = 0x4000e2a4;
__muldf3      = 0x4000c8f0;
__muldi3      = 0x40000650;
__mulsf3      = 0x4000c3dc;
__subdf3      = 0x4000c688;
__subsf3      = 0x4000c268;
__truncdfsf2  = 0x4000cd5c;
__udivdi3     = 0x4000d310;
__udivsi3     = 0x4000e21c;
__umoddi3     = 0x4000d770;
__umodsi3     = 0x4000e268;
__umulsidi3   = 0x4000dcf0;

/* Proprietary ROM function needed for proper clock configuration.
 */
rom_i2c_writeReg = 0x400072d8;

/* ROM functions the WiFi libraries of ESP8266_RTOS_SDK call.
 * Source: esp8266.rom.ld of ESP8266_RTOS_SDK and eagle.rom.addr.v6.ld of
 * ESP8266_NONOS_SDK.
 */
Cache_Read_Disable       = 0x400047f0;
ets_printf               = 0x400024cc;
ets_update_cpu_frequency = 0x40002f04;
lldesc_build_chain       = 0x40004f40;
