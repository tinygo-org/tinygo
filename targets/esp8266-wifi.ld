/* Linker script for the ESP8266 with mapped flash support. */

MEMORY
{
    /* Data RAM. Allows byte access. */
    DRAM  (rw) : ORIGIN = 0x3FFE8000, LENGTH = 96K
    /* Instruction RAM. */
    IRAM  (x)  : ORIGIN = 0x40100000, LENGTH = 32K
    /* Flash mapped through the instruction cache. */
    FLASH (rx) : ORIGIN = 0x40210000, LENGTH = 0xE0000
    /* User RTC memory. */
    RTC   (rw) : ORIGIN = 0x60001200, LENGTH = 0x200
}

ENTRY(tinygo_esp8266_boot)

SECTIONS
{
    .rtc.data :
    {
        _rtc_data_start = ABSOLUTE(.);
        *(.rtc.data .rtc.data.* .rtc.rodata .rtc.rodata.*)
        _rtc_data_end = ABSOLUTE(.);
    } >RTC

    .rtc.bss (NOLOAD) :
    {
        _rtc_bss_start = ABSOLUTE(.);
        *(.rtc.bss .rtc.bss.*)
        _rtc_bss_end = ABSOLUTE(.);
    } >RTC

    /* Exception vectors must be at fixed offsets from VECBASE. */
    .iram0.vectors :
    {
        _iram_start = ABSOLUTE(.);
        KEEP(*(.SystemInfoVector.text))
        . = ORIGIN(IRAM) + 0x10;
        KEEP(*(.DebugExceptionVector.text))
        . = ORIGIN(IRAM) + 0x20;
        KEEP(*(.NMIExceptionVector.text))
        . = ORIGIN(IRAM) + 0x30;
        KEEP(*(.KernelExceptionVector.text))
        . = ORIGIN(IRAM) + 0x50;
        KEEP(*(.UserExceptionVector.text))
        . = ORIGIN(IRAM) + 0x70;
        KEEP(*(.DoubleExceptionVector.text))
        *(.*Vector.literal)
        *(.UserEnter.literal .UserEnter.text)
        . = ALIGN(16);
    } >IRAM

    .iram0.text :
    {
        _iram_text_start = ABSOLUTE(.);
        /* If core global data is mapped to IRAM this catches it. */
        KEEP(*(.iram0.text .iram0.text.*))
        KEEP(*(.iram1 .iram1.*))
        KEEP(*libpp.a:(.literal.* .text.*))
        KEEP(*libphy.a:(.literal.* .text.*))
        . = ALIGN(4);
        _iram_text_end = ABSOLUTE(.);
    } >IRAM

    .iram0.bss (NOLOAD) :
    {
        . = ALIGN(4);
        _iram_bss_start = ABSOLUTE(.);
        KEEP(*(.iram_bss .iram_bss.*))
        . = ALIGN(4);
        _iram_bss_end = ABSOLUTE(.);
        _iram_end = ABSOLUTE(.);
    } >IRAM

    /* Mutable global variables loaded by the ROM bootloader. */
    .data : ALIGN(4)
    {
        _sdata = ABSOLUTE(.);
        KEEP(*(.gnu.linkonce.d.*))
        KEEP(*(.data1))
        KEEP(*(.sdata .sdata.*))
        KEEP(*(.dram0 .dram0.*))
        KEEP(*(.data .data.*))
        KEEP(*(.dram1 .dram1.*))
        . = ALIGN(4);
        _edata = ABSOLUTE(.);
    } >DRAM

    /* Zero-initialized global variables. */
    .bss (NOLOAD) : ALIGN(4)
    {
        . = ALIGN(4);
        _sbss = ABSOLUTE(.);
        KEEP(*(.dynsbss))
        KEEP(*(.sbss .sbss.*))
        KEEP(*(.scommon))
        KEEP(*(.sbss2 .sbss2.*))
        KEEP(*(.dynbss))
        KEEP(*(.gnu.linkonce.sb.*))
        KEEP(*(.gnu.linkonce.b.*))
        KEEP(*(.bss .bss.*))
        KEEP(*(COMMON))
        . = ALIGN(4);
        _ebss = ABSOLUTE(.);
    } >DRAM

    /* Code and constants mapped to flash. Blob core and net80211 code uses
     * function sections which live here. */
    .flash.text :
    {
        _stext = ABSOLUTE(.);
        _text_start = ABSOLUTE(.);
        KEEP(*(.text2 .text2.* .literal2 .literal2.*))
        KEEP(*(.literal .literal.* .text .text.*))
        KEEP(*(.irom0.literal .irom0.text .irom.literal .irom.text .irom.text.literal))
        KEEP(*(.wifi0iram .wifi0iram.*))
        KEEP(*(.stub .gnu.warning .gnu.linkonce.literal.* .gnu.linkonce.t.*))
        . = ALIGN(4);
        _text_end = ABSOLUTE(.);
        _etext = ABSOLUTE(.);
    } >FLASH

    .flash.rodata : ALIGN(4)
    {
        _rodata_start = ABSOLUTE(.);
        KEEP(*(.rodata_desc .rodata_desc.* .rodata_custom_desc .rodata_custom_desc.*))
        KEEP(*(.rodata2 .rodata2.*))
        KEEP(*(.rodata .rodata.*))
        KEEP(*(.irom1.text))
        KEEP(*(.gnu.linkonce.r.*))
        KEEP(*(.rodata1))
        . = ALIGN(4);
        __init_array_start = ABSOLUTE(.);
        KEEP(*(.init_array .init_array.*))
        __init_array_end = ABSOLUTE(.);
        __XT_EXCEPTION_TABLE_ = ABSOLUTE(.);
        *(.xt_except_table)
        *(.gcc_except_table .gcc_except_table.*)
        . = ALIGN(4);
        _lit4_start = ABSOLUTE(.);
        *(.lit4 .lit4.*)
        _lit4_end = ABSOLUTE(.);
        . = ALIGN(4);
        _rodata_end = ABSOLUTE(.);
    } >FLASH

    /* Runtime heap after static DRAM data. */
    .dram_end (NOLOAD) :
    {
        . = ALIGN(16);
        _heap_start = ABSOLUTE(.);
    } >DRAM
}

/* Leave room for the runtime stack between the heap and stack top. */
_heap_end = ORIGIN(DRAM) + LENGTH(DRAM) - 0x4000;
_stack_top = 0x40000000;

memcpy  = 0x4000df48;
memmove = 0x4000e04c;
memset  = 0x4000e190;

Cache_Read_Enable       = 0x40004678;
Cache_Read_Disable      = 0x400047f0;
ets_intr_lock           = 0x40000f74;
ets_intr_unlock         = 0x40000f80;
lldesc_build_chain      = 0x40004f40;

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

rom_i2c_writeReg = 0x400072d8;
