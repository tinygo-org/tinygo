/* Linker script for the ESP32-C5.
 * The memory layout is like the ESP32-C6, with 384kB of SRAM.
 * See ESP-IDF components/soc/esp32c5/include/soc/soc.h.
 *
 * Code and read-only data share one flash window at 0x42000000.
 *
 * The ROM bootloader loads the image from flash offset 0x2000, and only loads
 * .data and .iram. .text and .rodata follow in flash and esp32c5.S maps them
 * 1:1. See targets/esp32c6.ld.
 *
 * Keep .data and .iram before the dummy sections. lld can calculate a wrong
 * value for a forward SIZEOF() reference, and then the image is corrupt.
 */
MEMORY
{
    /* HP-SRAM. IRAM and DRAM use the same address space. ROM .bss and .data start at
     * 0x4085E5A0. See ESP-IDF bootloader/subproject/main/ld/esp32c5/bootloader.ld. */
    SRAM (rwx) : ORIGIN = 0x40800000, LENGTH = 0x5E5A0

    /* Flash window, shared by code and read-only data. */
    FLASH (rx) : ORIGIN = 0x42000000, LENGTH = 16M
}

/* The entry point. It is set in the image flashed to the chip, so must be
 * defined.
 */
ENTRY(call_start_cpu0)

SECTIONS
{
    /* === SRAM sections (loaded by ROM bootloader) === */

    /* Put the stack at the bottom of SRAM, so that the application will
     * crash on stack overflow instead of silently corrupting memory.
     * See: http://blog.japaric.io/stack-overflow-protection/
     */
    .stack (NOLOAD) :
    {
        . = ALIGN(16);
        . += _stack_size;
        _stack_top = .;
    } >SRAM

    /* Global variables that are mutable and zero-initialized.
     * These must be zeroed at startup (unlike data, which is loaded by the
     * bootloader).
     */
    .bss (NOLOAD) : ALIGN(4)
    {
        . = ALIGN (4);
        _sbss = ABSOLUTE(.);
        *(.sbss .sbss.*)
        *(SORT_BY_ALIGNMENT(.bss .bss.*))
        *(COMMON)
        . = ALIGN (4);
        _ebss = ABSOLUTE(.);
    } >SRAM

    /* Mutable global variables. This data (in the SRAM segment) is initialized
     * by the ROM bootloader.
     */
    .data : ALIGN(4)
    {
        . = ALIGN (4);
        _sdata = ABSOLUTE(.);
        *(.sdata .sdata.*)
        *(SORT_BY_ALIGNMENT(.data .data.*))
        *(.dram*)
        . = ALIGN (4);
        _edata = ABSOLUTE(.);
    } >SRAM

    /* Code that must run from IRAM (not flash-mapped), for example interrupt
     * vectors and code that runs before the flash has been mapped.
     * Since IRAM and DRAM share the same address space, this is placed
     * sequentially after .data in the same SRAM region.
     */
    .iram : ALIGN(4)
    {
        *(.init)      /* call_start_cpu0 (before flash is mapped) */
        *(.iram*)     /* code that must run from IRAM */
        *(.text.iram.*)
        *(.wifislprxiram*)
        *(.wifiextrairam*)
        *(.wifi0iram*)
        *(.wifislpiram*)
        *(.wifirxiram*)
        *(.wifiorslpiram*)
        *(.coexiram*)
        *(.high_perf_code_iram1*)
        *(.text.handleInterruptASM) /* must be in SRAM, within JAL range of _vector_table */
        . = ALIGN(256);
        *(.text.exception_vectors)
        . = ALIGN(4);
    } > SRAM

    /* Heap starts after IRAM. Goroutine stacks come from the heap and need
     * 16 byte alignment (RISC-V ELF psABI, integer calling convention). */
    . = ALIGN(16);
    _heap_start = ABSOLUTE(.);
    _heap_end = ORIGIN(SRAM) + LENGTH(SRAM);

    /* === FLASH sections (flash-mapped code and read-only data) === */

    /* Size of the RAM part of the image. Header, segments, padding to 16 bytes
     * and the SHA-256 digest, as written by builder/esp.go. */
    _ram_image_payload_size =
        0x18 +
        SIZEOF(.data) + ((SIZEOF(.data) != 0) ? 0x8 : 0) +
        SIZEOF(.iram) + 0x8;

    _ram_image_size =
        _ram_image_payload_size +
        16 - (_ram_image_payload_size % 16) +
        0x20;

    /* The ROM only loads the RAM part of the image, which starts at flash
     * offset 0x2000. .text and .rodata follow it in flash, so each offset in
     * the flash window is its flash offset. */
    .flash_dummy (NOLOAD) : ALIGN(4)
    {
        . += 0x2000 + _ram_image_size;
    } > FLASH

    /* Code stored in flash. This is the main program code. */
    .text : ALIGN(4)
    {
        *(.text .text.*)
        /* BLE code that ESP-IDF puts in flash unless BT_LE_CTRL_ADV_FAST_TX_EN is set,
         * see components/bt/controller/linker_esp_ble_controller.lf. */
        *(.adv_fast_execute_code_iram1*)
    } > FLASH

    /* Constant global variables, stored in flash. */
    .rodata : ALIGN(4)
    {
        *(.rodata*)
        *(.srodata*)
        . = ALIGN (4);
        _erodata = ABSOLUTE(.);
    } > FLASH

    PROVIDE(__flash_data_start = ALIGN(_erodata, 4096));
    PROVIDE(__flash_data_end = MAX(__flash_data_start, 0x42000000 + 4M));
    PROVIDE(__flash_data_phys = __flash_data_start - 0x42000000);

    /DISCARD/ :
    {
        *(.eh_frame)     /* we don't do exception handling in C */
    }

    /* For the garbage collector. */
    .tinygo_stacksizes (INFO) :
    {
        *(.tinygo_stacksizes)
    }
    .tinygo_arm_entries (INFO) :
    {
        *(.tinygo_arm_entries)
    }
}

/* Default stack size. */
_stack_size = 4K;


/* From ESP-IDF:
 * components/esp_rom/esp32c5/ld/esp32c5.rom.libc.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.libc-suboptimal_for_misaligned_mem.ld
 * The WiFi libraries copy keys into MMIO registers with memcpy, which needs the
 * word copies of the ROM version.
 */
memset  = 0x400004b8;
memcpy  = 0x400004bc;
memmove = 0x400004c0;

/* From ESP-IDF:
 * components/esp_rom/esp32c5/ld/esp32c5.rom.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.coexist.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.net80211.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.phy.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.pp.ld
 * components/esp_rom/esp32c5/ld/esp32c5.rom.version.ld
 * These are needed for WiFi support and are available on the Apache 2.0
 * license. Entries that the WiFi libraries replace are commented out, as in
 * esp-hal (esp-rom-sys/ld/esp32c5/rom).
 */

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM function interface esp32c5.rom.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group common
 ***************************************/

/* Functions */
rtc_get_reset_reason = 0x40000018;
rtc_get_wakeup_cause = 0x4000001c;
pmu_enable_unhold_pads = 0x40000020;
ets_printf = 0x40000024;
ets_install_putc1 = 0x40000028;
ets_install_putc2 = 0x4000002c;
ets_install_uart_printf = 0x40000030;
ets_install_usb_printf = 0x40000034;
ets_get_printf_channel = 0x40000038;
PROVIDE ( ets_delay_us = 0x4000003c );
ets_get_cpu_frequency = 0x40000040;
ets_update_cpu_frequency = 0x40000044;
ets_install_lock = 0x40000048;
UartRxString = 0x4000004c;
UartGetCmdLn = 0x40000050;
uart_tx_one_char = 0x40000054;
uart_tx_one_char2 = 0x40000058;
uart_tx_one_char3 = 0x4000005c;
uart_rx_one_char = 0x40000060;
uart_rx_one_char_block = 0x40000064;
uart_rx_intr_handler = 0x40000068;
uart_rx_readbuff = 0x4000006c;
uartAttach = 0x40000070;
uart_tx_flush = 0x40000074;
uart_tx_wait_idle = 0x40000078;
uart_div_modify = 0x4000007c;
ets_write_char_uart = 0x40000080;
uart_tx_switch = 0x40000084;
uart_buff_switch = 0x40000088;
roundup2 = 0x4000008c;
multofup = 0x40000090;
software_reset = 0x40000094;
software_reset_cpu = 0x40000098;
ets_clk_assist_debug_clock_enable = 0x4000009c;
clear_super_wdt_reset_flag = 0x400000a0;
disable_default_watchdog = 0x400000a4;
esp_rom_set_rtc_wake_addr = 0x400000a8;
esp_rom_get_rtc_wake_addr = 0x400000ac;
send_packet = 0x400000b0;
recv_packet = 0x400000b4;
GetUartDevice = 0x400000b8;
UartDwnLdProc = 0x400000bc;
GetSecurityInfoProc = 0x400000c0;
Uart_Init = 0x400000c4;
ets_set_user_start = 0x400000c8;
/* Data (.data, .bss, .rodata) */
ets_rom_layout_p = 0x4004fffc;
ets_ops_table_ptr = 0x4085fff8;
g_saved_pc = 0x4085fffc;


/***************************************
 Group miniz
 ***************************************/

/* Functions */
mz_adler32 = 0x400000cc;
mz_free = 0x400000d0;
tdefl_compress = 0x400000d4;
tdefl_compress_buffer = 0x400000d8;
tdefl_compress_mem_to_heap = 0x400000dc;
tdefl_compress_mem_to_mem = 0x400000e0;
tdefl_compress_mem_to_output = 0x400000e4;
tdefl_get_adler32 = 0x400000e8;
tdefl_get_prev_return_status = 0x400000ec;
tdefl_init = 0x400000f0;
tdefl_write_image_to_png_file_in_memory = 0x400000f4;
tdefl_write_image_to_png_file_in_memory_ex = 0x400000f8;
tinfl_decompress = 0x400000fc;
tinfl_decompress_mem_to_callback = 0x40000100;
tinfl_decompress_mem_to_heap = 0x40000104;
tinfl_decompress_mem_to_mem = 0x40000108;


/***************************************
 Group tjpgd
 ***************************************/

/* Functions */
jd_prepare = 0x4000010c;
jd_decomp = 0x40000110;


/***************************************
 Group spi_extmem_common
 ***************************************/

/* Functions */
esp_rom_spi_cmd_config = 0x40000114;
esp_rom_spi_cmd_start = 0x40000118;
esp_rom_spi_set_op_mode = 0x4000011c;


/***************************************
 Group spiflash_legacy
 ***************************************/

/* Functions */
esp_rom_spiflash_wait_idle = 0x40000120;
esp_rom_spiflash_write_encrypted = 0x40000124;
esp_rom_spiflash_write_encrypted_dest = 0x40000128;
esp_rom_spiflash_write_encrypted_enable = 0x4000012c;
esp_rom_spiflash_write_encrypted_disable = 0x40000130;
esp_rom_spiflash_erase_chip = 0x40000134;
_esp_rom_spiflash_erase_sector = 0x40000138;
_esp_rom_spiflash_erase_block = 0x4000013c;
_esp_rom_spiflash_write = 0x40000140;
_esp_rom_spiflash_read = 0x40000144;
_esp_rom_spiflash_unlock = 0x40000148;
_SPIEraseArea = 0x4000014c;
_SPI_write_enable = 0x40000150;
esp_rom_spiflash_erase_sector = 0x40000154;
esp_rom_spiflash_erase_block = 0x40000158;
esp_rom_spiflash_write = 0x4000015c;
esp_rom_spiflash_read = 0x40000160;
esp_rom_spiflash_unlock = 0x40000164;
SPIEraseArea = 0x40000168;
SPI_write_enable = 0x4000016c;
esp_rom_spiflash_config_param = 0x40000170;
esp_rom_spiflash_read_user_cmd = 0x40000174;
esp_rom_spiflash_select_qio_pins = 0x40000178;
esp_rom_spi_flash_auto_sus_res = 0x4000017c;
esp_rom_spi_flash_send_resume = 0x40000180;
esp_rom_spi_flash_update_id = 0x40000184;
esp_rom_spiflash_config_clk = 0x40000188;
esp_rom_spiflash_config_readmode = 0x4000018c;
esp_rom_spiflash_read_status = 0x40000190;
esp_rom_spiflash_read_statushigh = 0x40000194;
esp_rom_spiflash_write_status = 0x40000198;
esp_rom_spiflash_write_disable = 0x4000019c;
spi_cache_mode_switch = 0x400001a0;
spi_common_set_dummy_output = 0x400001a4;
spi_common_set_flash_cs_timing = 0x400001a8;
esp_rom_spi_set_address_bit_len = 0x400001ac;
SPILock = 0x400001b0;
SPIMasterReadModeCnfig = 0x400001b4;
SPI_Common_Command = 0x400001b8;
SPI_WakeUp = 0x400001bc;
SPI_block_erase = 0x400001c0;
SPI_chip_erase = 0x400001c4;
SPI_init = 0x400001c8;
SPI_page_program = 0x400001cc;
SPI_read_data = 0x400001d0;
SPI_sector_erase = 0x400001d4;
SelectSpiFunction = 0x400001d8;
SetSpiDrvs = 0x400001dc;
Wait_SPI_Idle = 0x400001e0;
spi_dummy_len_fix = 0x400001e4;
Disable_QMode = 0x400001e8;
Enable_QMode = 0x400001ec;
spi_flash_attach = 0x400001f0;
spi_flash_get_chip_size = 0x400001f4;
spi_flash_guard_set = 0x400001f8;
spi_flash_guard_get = 0x400001fc;
spi_flash_read_encrypted = 0x40000200;
/* Data (.data, .bss, .rodata) */
rom_spiflash_legacy_funcs = 0x4085fff0;
rom_spiflash_legacy_data = 0x4085ffec;
g_flash_guard_ops = 0x4085fff4;


/***************************************
 Group cache
 ***************************************/

/* Functions */
Cache_Get_Line_Size = 0x40000638;
Cache_Get_Mode = 0x4000063c;
Cache_Address_Through_Cache = 0x40000640;
ROM_Boot_Cache_Init = 0x40000644;
Cache_Sync_Items = 0x40000648;
Cache_Op_Addr = 0x4000064c;
Cache_Invalidate_Addr = 0x40000650;
Cache_Clean_Addr = 0x40000654;
Cache_WriteBack_Addr = 0x40000658;
Cache_WriteBack_Invalidate_Addr = 0x4000065c;
Cache_Invalidate_All = 0x40000660;
Cache_Clean_All = 0x40000664;
Cache_WriteBack_All = 0x40000668;
Cache_WriteBack_Invalidate_All = 0x4000066c;
Cache_Mask_All = 0x40000670;
Cache_UnMask_Dram0 = 0x40000674;
Cache_Suspend_Autoload = 0x40000678;
Cache_Resume_Autoload = 0x4000067c;
Cache_Start_Preload = 0x40000680;
Cache_Preload_Done = 0x40000684;
Cache_End_Preload = 0x40000688;
Cache_Config_Autoload = 0x4000068c;
Cache_Enable_Autoload = 0x40000690;
Cache_Disable_Autoload = 0x40000694;
Cache_Enable_PreLock = 0x40000698;
Cache_Disable_PreLock = 0x4000069c;
Cache_Lock_Items = 0x400006a0;
Cache_Lock_Addr = 0x400006a4;
Cache_Unlock_Addr = 0x400006a8;
Cache_Disable_Cache = 0x400006ac;
Cache_Enable_Cache = 0x400006b0;
Cache_Suspend_Cache = 0x400006b4;
Cache_Resume_Cache = 0x400006b8;
Cache_Freeze_Enable = 0x400006bc;
Cache_Freeze_Disable = 0x400006c0;
PROVIDE ( Cache_Set_IDROM_MMU_Size = 0x400006c4 );
Cache_Get_IROM_MMU_End = 0x400006c8;
Cache_Get_DROM_MMU_End = 0x400006cc;
Cache_MMU_Init = 0x400006d0;
Cache_MSPI_MMU_Set = 0x400006d4;
Cache_MSPI_MMU_Set_Secure = 0x400006d8;
Cache_Count_Flash_Pages = 0x400006dc;
Cache_Travel_Tag_Memory = 0x400006e0;
Cache_Get_Virtual_Addr = 0x400006e4;
flash2spiram_instruction_offset = 0x400006e8;
flash2spiram_rodata_offset = 0x400006ec;
flash_instr_rodata_start_page = 0x400006f0;
flash_instr_rodata_end_page = 0x400006f4;
Cache_Set_IDROM_MMU_Info = 0x400006f8;
Cache_Flash_To_SPIRAM_Copy = 0x400006fc;
/* Data (.data, .bss, .rodata) */
rom_cache_op_cb = 0x4085ffcc;
rom_cache_internal_table_ptr = 0x4085ffc8;


/***************************************
 Group clock
 ***************************************/

/* Functions */
ets_clk_get_xtal_freq = 0x40000700;
ets_clk_get_cpu_freq = 0x40000704;


/***************************************
 Group gpio
 ***************************************/

/* Functions */
gpio_set_output_level = 0x40000708;
gpio_get_input_level = 0x4000070c;
gpio_matrix_in = 0x40000710;
gpio_matrix_out = 0x40000714;
gpio_bypass_matrix_in = 0x40000718;
/* gpio_output_disable = 0x4000071c; */
/* gpio_output_enable = 0x40000720; */
gpio_pad_input_disable = 0x40000724;
gpio_pad_input_enable = 0x40000728;
gpio_pad_pulldown = 0x4000072c;
gpio_pad_pullup = 0x40000730;
gpio_pad_select_gpio = 0x40000734;
gpio_pad_set_drv = 0x40000738;
gpio_pad_unhold = 0x4000073c;
gpio_pad_hold = 0x40000740;


/***************************************
 Group interrupts
 ***************************************/

/* Functions */
esprv_intc_int_set_priority = 0x40000744;
esprv_intc_int_set_threshold = 0x40000748;
esprv_intc_int_enable = 0x4000074c;
esprv_intc_int_disable = 0x40000750;
esprv_intc_int_set_type = 0x40000754;
PROVIDE( intr_handler_set = 0x40000758 );
intr_matrix_set = 0x4000075c;
ets_intr_register_ctx = 0x40000760;
ets_intr_lock = 0x40000764;
ets_intr_unlock = 0x40000768;
ets_isr_attach = 0x4000076c;
ets_isr_mask = 0x40000770;
ets_isr_unmask = 0x40000774;


/***************************************
 Group crc
 ***************************************/

/* Functions */
crc32_le = 0x40000778;
crc16_le = 0x4000077c;
crc8_le = 0x40000780;
crc32_be = 0x40000784;
crc16_be = 0x40000788;
crc8_be = 0x4000078c;
esp_crc8 = 0x40000790;
/* Data (.data, .bss, .rodata) */
crc32_le_table_ptr = 0x4004fff8;
crc16_le_table_ptr = 0x4004fff4;
crc8_le_table_ptr = 0x4004fff0;
crc32_be_table_ptr = 0x4004ffec;
crc16_be_table_ptr = 0x4004ffe8;
crc8_be_table_ptr = 0x4004ffe4;


/***************************************
 Group md5
 ***************************************/

/* Functions */
md5_vector = 0x40000794;
MD5Init = 0x40000798;
MD5Update = 0x4000079c;
MD5Final = 0x400007a0;


/***************************************
 Group hwcrypto
 ***************************************/

/* Functions */
ets_sha_enable = 0x400007a4;
ets_sha_disable = 0x400007a8;
ets_sha_get_state = 0x400007ac;
ets_sha_init = 0x400007b0;
ets_sha_process = 0x400007b4;
ets_sha_starts = 0x400007b8;
ets_sha_update = 0x400007bc;
ets_sha_finish = 0x400007c0;
ets_sha_clone = 0x400007c4;
ets_hmac_enable = 0x400007c8;
ets_hmac_disable = 0x400007cc;
ets_hmac_calculate_message = 0x400007d0;
ets_hmac_calculate_downstream = 0x400007d4;
ets_hmac_invalidate_downstream = 0x400007d8;
ets_aes_enable = 0x400007dc;
ets_aes_disable = 0x400007e0;
ets_aes_setkey = 0x400007e4;
ets_aes_block = 0x400007e8;
ets_aes_setkey_dec = 0x400007ec;
ets_aes_setkey_enc = 0x400007f0;
ets_bigint_enable = 0x400007f4;
ets_bigint_disable = 0x400007f8;
ets_bigint_multiply = 0x400007fc;
ets_bigint_modmult = 0x40000800;
ets_bigint_modexp = 0x40000804;
ets_bigint_wait_finish = 0x40000808;
ets_bigint_getz = 0x4000080c;
ets_ds_enable = 0x40000810;
ets_ds_disable = 0x40000814;
ets_ds_start_sign = 0x40000818;
ets_ds_is_busy = 0x4000081c;
ets_ds_finish_sign = 0x40000820;
ets_ds_encrypt_params = 0x40000824;


/***************************************
 Group efuse
 ***************************************/

/* Functions */
ets_efuse_read = 0x40000828;
ets_efuse_program = 0x4000082c;
ets_efuse_clear_program_registers = 0x40000830;
ets_efuse_write_key = 0x40000834;
ets_efuse_get_read_register_address = 0x40000838;
ets_efuse_get_key_purpose = 0x4000083c;
ets_efuse_key_block_unused = 0x40000840;
ets_efuse_find_unused_key_block = 0x40000844;
ets_efuse_rs_calculate = 0x40000848;
ets_efuse_count_unused_key_blocks = 0x4000084c;
ets_efuse_secure_boot_enabled = 0x40000850;
ets_efuse_secure_boot_aggressive_revoke_enabled = 0x40000854;
ets_efuse_cache_encryption_enabled = 0x40000858;
ets_efuse_download_modes_disabled = 0x4000085c;
ets_efuse_find_purpose = 0x40000860;
ets_efuse_force_send_resume = 0x40000864;
ets_efuse_get_flash_delay_us = 0x40000868;
ets_efuse_get_uart_print_control = 0x4000086c;
ets_efuse_direct_boot_mode_disabled = 0x40000870;
ets_efuse_security_download_modes_enabled = 0x40000874;
ets_efuse_jtag_disabled = 0x40000878;
ets_efuse_usb_print_is_disabled = 0x4000087c;
ets_efuse_usb_download_mode_disabled = 0x40000880;
ets_efuse_usb_device_disabled = 0x40000884;
ets_efuse_secure_boot_fast_wake_enabled = 0x40000888;
ets_jtag_enable_temporarily = 0x4000088c;


/***************************************
 Group key_mgr
 ***************************************/

/* Functions */
esp_rom_check_recover_key = 0x40000890;
esp_rom_km_huk_conf = 0x40000894;
esp_rom_km_huk_risk = 0x40000898;


/***************************************
 Group secureboot
 ***************************************/

/* Functions */
ets_emsa_pss_verify = 0x4000089c;
ets_rsa_pss_verify = 0x400008a0;
ets_ecdsa_verify = 0x400008a4;
ets_secure_boot_verify_bootloader_with_keys = 0x400008a8;
ets_secure_boot_verify_signature = 0x400008ac;
ets_secure_boot_read_key_digests = 0x400008b0;
ets_mgf1_sha256 = 0x400008b4;
ets_secure_boot_revoke_public_key_digest = 0x400008b8;


/***************************************
 Group usb_device_uart
 ***************************************/

/* Functions */
usb_serial_device_rx_one_char = 0x40000ab8;
usb_serial_device_rx_one_char_block = 0x40000abc;
usb_serial_device_tx_flush = 0x40000ac0;
usb_serial_device_tx_one_char = 0x40000ac4;


/***************************************
 Group recovery_bootloader
 ***************************************/

/* Functions */
ets_get_bootloader_offset = 0x40001544;
ets_set_bootloader_offset = 0x40001548;


/***************************************
 Group lldesc
 ***************************************/

/* Functions */
lldesc_build_chain = 0x4000154c;


/***************************************
 Group sip
 ***************************************/

/* Functions */
sip_after_tx_complete = 0x40001550;
sip_alloc_to_host_evt = 0x40001554;
sip_download_begin = 0x40001558;
sip_get_ptr = 0x4000155c;
sip_get_state = 0x40001560;
sip_init_attach = 0x40001564;
sip_install_rx_ctrl_cb = 0x40001568;
sip_install_rx_data_cb = 0x4000156c;
sip_is_active = 0x40001570;
sip_post_init = 0x40001574;
sip_reclaim_from_host_cmd = 0x40001578;
sip_reclaim_tx_data_pkt = 0x4000157c;
sip_send = 0x40001580;
sip_to_host_chain_append = 0x40001584;
sip_to_host_evt_send_done = 0x40001588;


/***************************************
 Group slc
 ***************************************/

/* Functions */
slc_add_credits = 0x4000158c;
slc_enable = 0x40001590;
slc_from_host_chain_fetch = 0x40001594;
slc_from_host_chain_recycle = 0x40001598;
slc_has_pkt_to_host = 0x4000159c;
slc_init_attach = 0x400015a0;
slc_init_credit = 0x400015a4;
slc_reattach = 0x400015a8;
slc_send_to_host_chain = 0x400015ac;
slc_set_host_io_max_window = 0x400015b0;
slc_to_host_chain_recycle = 0x400015b4;

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM function interface esp32c5.rom.coexist.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_coexist
 ***************************************/

/* Functions */
esp_coex_rom_version_get = 0x40000ac8;
coex_bt_release = 0x40000acc;
coex_bt_request = 0x40000ad0;
coex_core_ble_conn_dyn_prio_get = 0x40000ad4;
coex_core_event_duration_get = 0x40000ad8;
coex_core_pti_get = 0x40000adc;
coex_core_release = 0x40000ae0;
coex_core_request = 0x40000ae4;
coex_core_status_get = 0x40000ae8;
/* coex_core_timer_idx_get = 0x40000aec; */
coex_event_duration_get = 0x40000af0;
coex_hw_timer_disable = 0x40000af4;
coex_hw_timer_enable = 0x40000af8;
coex_hw_timer_set = 0x40000afc;
coex_schm_interval_set = 0x40000b00;
coex_schm_lock = 0x40000b04;
coex_schm_unlock = 0x40000b08;
/*coex_status_get = 0x40000b0c;*/
coex_wifi_release = 0x40000b10;
esp_coex_ble_conn_dynamic_prio_get = 0x40000b14;
/* Data (.data, .bss, .rodata) */
coex_env_ptr = 0x4085ffc4;
coex_pti_tab_ptr = 0x4085ffc0;
coex_schm_env_ptr = 0x4085ffbc;
coexist_funcs = 0x4085ffb8;
g_coa_funcs_p = 0x4085ffb4;
g_coex_param_ptr = 0x4085ffb0;

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM function interface esp32c5.rom.net80211.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_net80211
 ***************************************/

/* Functions */
esp_net80211_rom_version_get = 0x40000b18;
esp_wifi_internal_tx = 0x40000b1c;
ampdu_dispatch = 0x40000b20;
ampdu_dispatch_all = 0x40000b24;
ampdu_dispatch_as_many_as_possible = 0x40000b28;
ampdu_dispatch_movement = 0x40000b2c;
ampdu_dispatch_upto = 0x40000b30;
chm_is_at_home_channel = 0x40000b34;
cnx_node_is_existing = 0x40000b38;
cnx_node_search = 0x40000b3c;
ic_ebuf_recycle_rx = 0x40000b40;
ic_ebuf_recycle_tx = 0x40000b44;
ic_reset_rx_ba = 0x40000b48;
ic_ebuf_alloc = 0x40000b4c;
/* ic_reset_extra_softap_rx_ba = 0x40000b50; */
ieee80211_align_eb = 0x40000b54;
ieee80211_ampdu_reorder = 0x40000b58;
ieee80211_ampdu_start_age_timer = 0x40000b5c;
/*ieee80211_encap_esfbuf = 0x40000b60;*/
ieee80211_is_tx_allowed = 0x40000b64;
ieee80211_output_pending_eb = 0x40000b68;
ieee80211_output_process = 0x40000b6c;
/*ieee80211_set_tx_desc = 0x40000b70;*/
ieee80211_classify = 0x40000b74;
ieee80211_copy_eb_header = 0x40000b78;
ieee80211_recycle_cache_eb = 0x40000b7c;
ieee80211_search_node = 0x40000b80;
ieee80211_crypto_encap = 0x40000b84;
ieee80211_crypto_decap = 0x40000b88;
ieee80211_decap = 0x40000b8c;
ieee80211_set_tx_pti = 0x40000b90;
ieee80211_gettid = 0x40000b94;
ieee80211_post_hmac_tx = 0x40000b98;
ieee80211_alloc_tx_buf = 0x40000b9c;
ieee80211_output_do = 0x40000ba0;
ieee80211_find_elem_match = 0x40000ba4;
ieee80211_find_ie_match = 0x40000ba8;
ieee80211_find_elem = 0x40000bac;
ieee80211_find_ext_elem = 0x40000bb0;
ieee80211_find_ie = 0x40000bb4;
ieee80211_find_ext_ie = 0x40000bb8;
ieee80211_merge_mbssid_profile = 0x40000bbc;
ieee80211_encap_esfbuf_htc = 0x40000bc0;
wifi_get_macaddr = 0x40000bc4;
wifi_rf_phy_disable = 0x40000bc8;
wifi_rf_phy_enable = 0x40000bcc;
wifi_is_started = 0x40000bd0;
/*sta_input = 0x40000bd4;*/
/* sta_rx_eapol = 0x40000bd8; */
/* sta_reset_beacon_timeout = 0x40000bdc; */
/* sta_get_beacon_timeout = 0x40000be0; */
ampdu_process_multicast_address_qos_frame = 0x40000be4;
/* Data (.data, .bss, .rodata) */
net80211_funcs = 0x4085ffac;
g_scan = 0x4085ffa8;
g_chm = 0x4085ffa4;
g_ic_ptr = 0x4085ffa0;
g_hmac_cnt_ptr = 0x4085ff9c;
g_tx_cacheq_ptr = 0x4085ff98;
s_netstack_free = 0x4085ff94;
s_encap_amsdu_func = 0x4085ff90;
mesh_rxcb = 0x4085ff8c;
sta_rxcb = 0x4085ff88;
s_netstack_ref = 0x4085ff84;
g_sta_connected_flag = 0x4085ff81;
g_itwt_fid = 0x4085ff80;
g_misc_nvs = 0x4085ff7c;
esp_test_dump_htc = 0x4085ff78;

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM function interface esp32c5.rom.phy.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_phy
 ***************************************/

/* Functions */
phy_param_addr = 0x400010dc;
chip752_phyrom_version = 0x400010e0;
chip752_phyrom_version_num = 0x400010e4;
/* Data (.data, .bss, .rodata) */
phy_rom_phyFuns = 0x4085fb80;
phy_rom_phyFuns_eco1 = 0x4085fc6c;
phy_param_rom = 0x4085fc70;

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM function interface esp32c5.rom.pp.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_pp
 ***************************************/

/* Functions */
esp_pp_rom_version_get = 0x40000be8;
RC_GetBlockAckTime = 0x40000bec;
ebuf_list_remove = 0x40000bf0;
esf_buf_alloc = 0x40000bf4;
esf_buf_alloc_dynamic = 0x40000bf8;
esf_buf_recycle = 0x40000bfc;
GetAccess = 0x40000c00;
hal_mac_is_low_rate_enabled = 0x40000c04;
hal_mac_tx_get_blockack = 0x40000c08;
/*hal_mac_tx_set_ppdu = 0x40000c0c;*/
hal_mac_tx_clr_mplen = 0x40000c10;
hal_mac_get_txq_state = 0x40000c14;
hal_mac_clr_txq_state = 0x40000c18;
hal_mac_get_txq_complete = 0x40000c1c;
hal_mac_deinit_twt_tx = 0x40000c20;
hal_mac_is_dma_enable = 0x40000c24;
hal_he_get_bss_color = 0x40000c28;
hal_he_set_ersu = 0x40000c2c;
hal_he_get_mplen_addr_start = 0x40000c30;
hal_he_get_mplen_addr_end = 0x40000c34;
hal_he_set_bf_report_rate = 0x40000c38;
hal_he_set_ersu_ack_rate = 0x40000c3c;
hal_he_get_aid = 0x40000c40;
hal_random = 0x40000c44;
hal_enable_tx_statistics = 0x40000c48;
hal_enable_rx_statistics = 0x40000c4c;
hal_enable_tsf_timer = 0x40000c50;
hal_wdev_timer_target_enable = 0x40000c54;
hal_wdev_timer_set_target = 0x40000c58;
hal_tsf_timer_set_target = 0x40000c5c;
hal_tsf_clear_soc_wakeup_request = 0x40000c60;
hal_get_tsf_time = 0x40000c64;
hal_get_sta_tsf = 0x40000c68;
ic_get_trc = 0x40000c74;
/* ic_mac_deinit = 0x40000c78; */
/* ic_mac_init = 0x40000c7c; */
ic_interface_enabled = 0x40000c80;
is_lmac_idle = 0x40000c84;
ic_get_he_rts_threshold_bytes = 0x40000c88;
lmacAdjustTimestamp = 0x40000c8c;
lmacDiscardAgedMSDU = 0x40000c90;
/*lmacDiscardMSDU = 0x40000c94;*/
lmacEndFrameExchangeSequence = 0x40000c98;
lmacIsIdle = 0x40000c9c;
lmacIsLongFrame = 0x40000ca0;
lmacMSDUAged = 0x40000ca4;
lmacPostTxComplete = 0x40000ca8;
lmacProcessAllTxTimeout = 0x40000cac;
lmacProcessCollisions = 0x40000cb0;
lmacProcessRxSucData = 0x40000cb4;
lmacReachLongLimit = 0x40000cb8;
lmacReachShortLimit = 0x40000cbc;
lmacRecycleMPDU = 0x40000cc0;
lmacRxDone = 0x40000cc4;
lmacSetTxFrame = 0x40000cc8;
lmacTxDone = 0x40000ccc;
/*lmacTxFrame = 0x40000cd0;*/
/* lmacDisableTransmit = 0x40000cd4; */
lmacDiscardFrameExchangeSequence = 0x40000cd8;
lmacProcessCollision = 0x40000cdc;
lmacProcessAckTimeout = 0x40000ce0;
lmacProcessShortRetryFail = 0x40000ce4;
lmacProcessCollisions_task = 0x40000ce8;
lmacProcessTxRtsError = 0x40000cec;
lmacProcessTxError = 0x40000cf0;
lmacProcessCtsTimeout = 0x40000cf4;
lmacProcessLongRetryFail = 0x40000cf8;
lmacRetryTxFrame = 0x40000cfc;
lmacEndRetryAMPDUFail = 0x40000d00;
lmacProcessTxSuccess = 0x40000d04;
lmacProcessTxComplete = 0x40000d08;
lmacProcessLongFrameSuccess = 0x40000d0c;
lmacProcessShortFrameSuccess = 0x40000d10;
lmacProcessModemStateRxBeacon = 0x40000d14;
mac_tx_set_duration = 0x40000d18;
mac_tx_set_plcp0 = 0x40000d1c;
mac_tx_set_plcp1 = 0x40000d20;
mac_tx_set_plcp2 = 0x40000d24;
mac_tx_set_len = 0x40000d28;
mac_tx_set_htsig = 0x40000d2c;
mac_tx_set_vhtsig = 0x40000d30;
mac_tx_set_hesig = 0x40000d34;
mac_tx_set_tb = 0x40000d38;
mac_tx_set_mplen = 0x40000d3c;
mac_tx_set_txop_q = 0x40000d40;
mac_tx_set_pti = 0x40000d44;
/*pm_check_state = 0x40000d48;*/
pm_disable_dream_timer = 0x40000d4c;
pm_disable_sleep_delay_timer = 0x40000d50;
pm_dream = 0x40000d54;
pm_mac_wakeup = 0x40000d58;
pm_mac_sleep = 0x40000d5c;
pm_enable_active_timer = 0x40000d60;
pm_enable_sleep_delay_timer = 0x40000d64;
pm_local_tsf_process = 0x40000d68;
/* pm_set_beacon_filter = 0x40000d6c; */
/*pm_is_in_wifi_slice_threshold = 0x40000d70;*/
pm_is_waked = 0x40000d74;
/*pm_keep_alive = 0x40000d78;*/
/* pm_on_beacon_rx = 0x40000d7c; */
pm_on_data_rx = 0x40000d80;
pm_on_data_tx = 0x40000d84;
pm_on_tbtt = 0x40000d88;
pm_on_isr_sleep = 0x40000d8c;
pm_on_isr = 0x40000d90;
pm_on_isr_set_twt_target = 0x40000d94;
pm_on_isr_twt_wake = 0x40000d98;
pm_on_tsf_timer = 0x40000d9c;
pm_on_twt_force_tx = 0x40000da0;
/* pm_parse_beacon = 0x40000da4; */
/*pm_process_tim = 0x40000da8;*/
/* pm_rx_beacon_process = 0x40000dac; */
pm_rx_data_process = 0x40000db0;
pm_sleep = 0x40000db4;
pm_sleep_for = 0x40000db8;
/* pm_tbtt_process = 0x40000dbc; */
pm_tx_data_done_process = 0x40000dc0;
pm_allow_tx = 0x40000dc4;
pm_extend_tbtt_adaptive_servo = 0x40000dc8;
pm_scale_listen_interval = 0x40000dcc;
pm_parse_mbssid_element = 0x40000dd0;
pm_disconnected_wake = 0x40000dd4;
/*pm_tx_data_process = 0x40000dd8;*/
pm_is_twt_awake = 0x40000ddc;
pm_enable_twt_keep_alive = 0x40000de0;
pm_twt_on_tsf_timer = 0x40000de4;
/*pm_twt_process = 0x40000de8;*/
pm_is_twt_start = 0x40000dec;
pm_twt_set_target_wdev_time = 0x40000df0;
pm_twt_set_target_tsf = 0x40000df4;
pm_enable_twt_keep_alive_timer = 0x40000df8;
/*pm_mac_try_enable_modem_state = 0x40000dfc;*/
pm_beacon_monitor_tbtt_timeout_process = 0x40000e00;
/* pm_update_next_tbtt = 0x40000e04; */
pm_twt_disallow_tx = 0x40000e08;
/* pm_clear_wakeup_signal = 0x40000e0c; */
/* pm_mac_disable_tsf_tbtt_soc_wakeup = 0x40000e10; */
/* pm_mac_disable_tsf_tbtt_modem_wakeup = 0x40000e14; */
/* pm_mac_enable_tsf_tbtt_soc_wakeup = 0x40000e18; */
/* pm_mac_enable_tsf_tbtt_modem_wakeup = 0x40000e1c; */
/* pm_mac_modem_params_rt_update = 0x40000e20; */
pm_update_at_next_beacon = 0x40000e24;
tbtt_adaptive_setup = 0x40000e28;
tbtt_adaptive_servo = 0x40000e2c;
ppAMPDU2Normal = 0x40000e30;
ppHEAMPDU2Normal = 0x40000e34;
ppAssembleAMPDU = 0x40000e38;
ppCalFrameTimes = 0x40000e3c;
ppCalSubFrameLength = 0x40000e40;
ppCalTxAMPDULength = 0x40000e44;
ppCheckTxAMPDUlength = 0x40000e48;
ppDequeueRxq_Locked = 0x40000e4c;
ppDequeueTxQ = 0x40000e50;
ppEmptyDelimiterLength = 0x40000e54;
ppEnqueueRxq = 0x40000e58;
ppEnqueueTxDone = 0x40000e5c;
ppGetTxframe = 0x40000e60;
/*ppMapTxQueue = 0x40000e64;*/
/* ppProcTxSecFrame = 0x40000e68; */
ppProcessRxPktHdr = 0x40000e6c;
/*ppProcessTxQ = 0x40000e70;*/
ppRecordBarRRC = 0x40000e74;
ppRecycleAmpdu = 0x40000e78;
ppRecycleRxPkt = 0x40000e7c;
ppResortTxAMPDU = 0x40000e80;
ppResumeTxAMPDU = 0x40000e84;
/*ppRxFragmentProc = 0x40000e88;*/
/* ppRxPkt = 0x40000e8c; */
/* ppRxProtoProc = 0x40000e90; */
ppSearchTxQueue = 0x40000e94;
ppSearchTxframe = 0x40000e98;
ppSelectNextQueue = 0x40000e9c;
ppSubFromAMPDU = 0x40000ea0;
ppTask = 0x40000ea4;
ppTxPkt = 0x40000ea8;
ppTxProtoProc = 0x40000eac;
ppTxqUpdateBitmap = 0x40000eb0;
pp_coex_tx_request = 0x40000eb4;
pp_hdrsize = 0x40000eb8;
pp_post = 0x40000ebc;
pp_process_hmac_waiting_txq = 0x40000ec0;
ppDequeueTxDone_Locked = 0x40000ec4;
ppProcTxDone = 0x40000ec8;
ppMapWaitTxq = 0x40000ecc;
ppProcessWaitingQueue = 0x40000ed0;
ppDisableQueue = 0x40000ed4;
/* ppCalVHTDeliNum = 0x40000ed8; */
ppCalTxVHTSMPDULength = 0x40000edc;
ppCheckTxRTS = 0x40000ee0;
/*ppProcessLifeTime = 0x40000ee4;*/
ppProcTxCallback = 0x40000ee8;
ppCalPreFecPaddingFactor = 0x40000eec;
ppCalDeliNum = 0x40000ef0;
ppRemoveHTC = 0x40000ef4;
ppCheckTxHEAMPDUlength = 0x40000ef8;
ppCertSetRate = 0x40000efc;
ppSelectTxFormat = 0x40000f00;
ppCalTxHEAMPDULength = 0x40000f04;
pp_coex_tx_release = 0x40000f08;
ppAdd2AMPDUTail = 0x40000f0c;
ppDirectRecycleAmpdu = 0x40000f10;
ppRegressAmpdu = 0x40000f14;
pp_timer_do_process = 0x40000f18;
rcGetAmpduSched = 0x40000f1c;
rcUpdateRxDone = 0x40000f20;
rc_get_trc = 0x40000f24;
rc_get_trc_by_index = 0x40000f28;
rcAmpduLowerRate = 0x40000f2c;
rcampduuprate = 0x40000f30;
rcClearCurAMPDUSched = 0x40000f34;
rcClearCurSched = 0x40000f38;
rcClearCurStat = 0x40000f3c;
/*rcGetSched = 0x40000f40;*/
rcLowerSched = 0x40000f44;
rcSetTxAmpduLimit = 0x40000f48;
rcTxUpdatePer = 0x40000f4c;
rcUpdateAckSnr = 0x40000f50;
rcUpdateRate = 0x40000f54;
rcUpdateTxDone = 0x40000f58;
rcUpdateTxDoneAmpdu2 = 0x40000f5c;
rcUpSched = 0x40000f60;
rcReachRetryLimit = 0x40000f64;
rcGetDCMMaxRate = 0x40000f68;
rcGetSMPDURate = 0x40000f6c;
rcGetRate = 0x40000f70;
rx11AXRate2AMPDULimit = 0x40000f74;
rx11NRate2AMPDULimit = 0x40000f78;
rssi_margin = 0x40000f7c;
TRC_AMPDU_PER_DOWN_THRESHOLD = 0x40000f80;
TRC_AMPDU_PER_UP_THRESHOLD = 0x40000f84;
TRC_PER_IS_GOOD = 0x40000f88;
trc_calc_duration = 0x40000f8c;
trc_isTxAmpduOperational = 0x40000f90;
trc_onAmpduOp = 0x40000f94;
trc_SetTxAmpduState = 0x40000f98;
trc_tid_isTxAmpduOperational = 0x40000f9c;
trcAmpduSetState = 0x40000fa0;
trc_set_bf_report_rate = 0x40000fa4;
trc_onPPTxDone = 0x40000fa8;
wDevCheckBlockError = 0x40000fac;
wDev_AppendRxBlocks = 0x40000fb0;
wDev_DiscardFrame = 0x40000fb4;
wDev_GetNoiseFloor = 0x40000fb8;
wDev_IndicateAmpdu = 0x40000fbc;
wDev_IndicateFrame = 0x40000fc0;
wdev_mac_reg_load = 0x40000fc4;
wdev_mac_reg_store = 0x40000fc8;
wdev_mac_special_reg_load = 0x40000fcc;
wdev_mac_special_reg_store = 0x40000fd0;
wdev_mac_wakeup = 0x40000fd4;
wdev_mac_sleep = 0x40000fd8;
wDev_ProcessFiq = 0x40000fdc;
/*wDev_ProcessRxSucData = 0x40000fe0;*/
wdevProcessRxSucDataAll = 0x40000fe4;
wdev_csi_len_align = 0x40000fe8;
wDev_IndicateBeaconMemoryFrame = 0x40000fec;
wDev_ProcessBeaconMemoryRxSuc = 0x40000ff0;
wdevProcessModemStateRxBeacon = 0x40000ff4;
wdev_is_data_in_rxlist = 0x40000ff8;
wdev_process_tbtt = 0x40000ffc;
wdev_process_tsf_timer = 0x40001000;
wdev_process_beacon_filter = 0x40001004;
wdev_process_mac_modem_beacon_miss = 0x40001008;
config_is_cache_tx_buf_enabled = 0x4000100c;
esp_test_disable_tx_statistics = 0x40001018;
esp_test_enable_tx_statistics = 0x4000101c;
esp_test_clr_tx_statistics = 0x40001020;
esp_test_get_tx_statistics = 0x40001024;
esp_test_clr_tx_tb_statistics = 0x40001028;
esp_test_get_tx_tb_statistics = 0x4000102c;
/*esp_test_tx_process_complete = 0x40001030;*/
esp_test_tx_process_txq_state = 0x40001034;
esp_test_tx_enab_statistics = 0x40001038;
esp_test_tx_tb_complete = 0x4000103c;
esp_test_tx_count_retry = 0x40001040;
esp_test_tx_count_collision = 0x40001044;
esp_test_tx_count_timeout = 0x40001048;
esp_test_rx_process_complete = 0x4000104c;
esp_test_clr_rx_statistics = 0x40001050;
esp_test_get_rx_statistics = 0x40001054;
esp_test_set_rx_error_occurs = 0x40001058;
esp_test_get_rx_error_occurs = 0x4000105c;
esp_test_clr_rx_error_occurs = 0x40001060;
esp_test_disable_rx_statistics = 0x40001064;
esp_test_enable_rx_statistics = 0x40001068;
esp_test_rx_parse_mu = 0x4000106c;
esp_test_get_rx_mu_statistics = 0x40001070;
esp_test_clr_rx_mu_statistics = 0x40001074;
esp_test_enable_rx_mu_statistics = 0x40001078;
esp_test_disable_rx_mu_statistics = 0x4000107c;
test_tx_fail_statistics = 0x40001080;
test_tx_succ_statistics = 0x40001084;
test_rx_process_complete_noeb = 0x40001088;
test_rx_process_complete_retry = 0x4000108c;
test_mumimo_get_heltf_num = 0x40001090;
test_mimo_update_user_info = 0x40001094;
test_parse_rx_mu_mimo = 0x40001098;
test_nonmimo_update_user_info = 0x4000109c;
test_rx_parse_mumimo_complete_sigb = 0x400010a0;
test_get_nonmumimo_common = 0x400010a4;
test_rx_parse_nonmumimo_complete_sigb = 0x400010a8;
test_rx_parse_nonmumimo = 0x400010ac;
wifi_he_get_hetb_tid_bitmap = 0x400010b0;
wifi_he_get_hetb_tid_bawin = 0x400010b4;
ht_get_min_subframe_len = 0x400010b8;
vht_get_min_subframe_len = 0x400010bc;
he_get_min_subframe_len = 0x400010c0;
he_get_min_subframe_len_dcm = 0x400010c4;
is_ndpa_to_dut = 0x400010c8;
is_use_muedca = 0x400010cc;
pwr_hal_clear_mac_modem_state_wakeup_protect_signal = 0x400010d0;
get_estimated_batime = 0x400010d4;
get_sublen_offset = 0x400010d8;
/* Data (.data, .bss, .rodata) */
our_instances_ptr = 0x4004ffe0;
pTxRx = 0x4085ff74;
lmacConfMib_ptr = 0x4085ff70;
our_wait_eb = 0x4085ff6c;
our_tx_eb = 0x4085ff68;
pp_wdev_funcs = 0x4085ff64;
g_osi_funcs_p = 0x4085ff60;
wDevCtrl_ptr = 0x4085ff5c;
g_wdev_last_desc_reset_ptr = 0x4004ffdc;
wDevMacSleep_ptr = 0x4085ff58;
g_lmac_cnt_ptr = 0x4085ff54;
our_controls_ptr = 0x4004ffd8;
pp_sig_cnt_ptr = 0x4085ff50;
g_eb_list_desc_ptr = 0x4085ff4c;
s_fragment_ptr = 0x4085ff48;
if_ctrl_ptr = 0x4085ff44;
g_intr_lock_mux = 0x4085ff40;
g_wifi_global_lock = 0x4085ff3c;
s_wifi_queue = 0x4085ff38;
pp_task_hdl = 0x4085ff34;
s_pp_task_create_sem = 0x4085ff30;
s_pp_task_del_sem = 0x4085ff2c;
xphyQueue = 0x4085ff28;
ap_no_lr_ptr = 0x4085ff24;
rc11ASchedTbl_ptr = 0x4085ff20;
rc11BSchedTbl_ptr = 0x4085ff1c;
rc11NSchedTbl_ptr = 0x4085ff18;
rcLoRaSchedTbl_ptr = 0x4085ff14;
BasicOFDMSched_ptr = 0x4085ff10;
trc_ctl_ptr = 0x4085ff0c;
g_wifi_menuconfig_ptr = 0x4085ff08;
g_pm_cnt_ptr = 0x4085ff04;
g_pm_ptr = 0x4085ff00;
g_pm_cfg_ptr = 0x4085fefc;
g_pm_twt_ptr = 0x4085fef8;
g_esp_mesh_quick_funcs_ptr = 0x4085fef4;
g_txop_queue_status_ptr = 0x4085fef0;
g_mac_sleep_en_ptr = 0x4085feec;
g_mesh_is_root_ptr = 0x4085fee8;
g_mesh_topology_ptr = 0x4085fee4;
g_mesh_init_ps_type_ptr = 0x4085fee0;
g_mesh_is_started_ptr = 0x4085fedc;
g_config_func = 0x4085fed8;
g_net80211_tx_func = 0x4085fed4;
g_timer_func = 0x4085fed0;
g_dbg_interp_tsf = 0x4085fecc;
g_dbg_interp_tsf_end = 0x4085fec8;
g_dbg_closrf_tsf = 0x4085fec4;
g_dbg_closrf_idx = 0x4085fec0;
g_dbg_closrf_blk = 0x4085febc;
s_michael_mic_failure_cb = 0x4085feb8;
wifi_sta_rx_probe_req = 0x4085feb4;
g_tx_done_cb_func = 0x4085feb0;
g_per_conn_trc = 0x4085fe58;
rx_beacon_count = 0x4085fe54;
rx_beacon_tim_count = 0x4085fe50;
rx_beacon_tim_udata = 0x4085fe4c;
rx_beacon_tim_udata_bitmap = 0x4085fe48;
rx_beacon_tim_bdata = 0x4085fe44;
rx_beacon_tim_bdata_bitmapctl = 0x4085fe40;
rx_beacon_tim_bdata_bitmap_trans = 0x4085fe3c;
rx_beacon_tim_bdata_bitmap_mbssid_self = 0x4085fe38;
rx_beacon_tim_bdata_bitmap_mbssid_other = 0x4085fe34;
rx_beacon_dtim_tim = 0x4085fe30;
rx_beacon_dtim_tim_mcast = 0x4085fe2c;
ampdu_delay = 0x4085fe28;
s_ht_ampdu_density_us = 0x4085fc8a;
s_ht_ampdu_density = 0x4085fc89;
s_running_phy_type = 0x4085fc88;
complete_ena_tb_seqno = 0x4085fe24;
complete_ena_tb_final = 0x4085fe20;
complete_ena_tb_count = 0x4085fe1c;
s_he_min_len_bytes = 0x4085fde0;
s_he_dcm_min_len_bytes = 0x4085fdc0;
g_wdev_dbg_rx_ptr = 0x4085fdbc;
s_mplen_txq_bitmap = 0x4085fdac;
s_mplen_be_high_bitmap = 0x4085fda8;
s_phy_get_max_pwr = 0x4085fd50;
esp_wifi_cert_tx_mcs = 0x4085fc84;
esp_wifi_cert_tx_bcc = 0x4085fc80;
esp_wifi_cert_tx_ltf = 0x4085fc7c;
esp_wifi_cert_tx_gi = 0x4085fc78;
esp_wifi_cert_tx_nss = 0x4085fc74;
esp_wifi_cert_tx_ersu = 0x4085fd4c;
g_mac_deinit_count = 0x4085fd48;
g_mac_deinit_rxing = 0x4085fd45;
g_mac_deinit_txing = 0x4085fd44;
s_bars = 0x4085fd34;
esp_test_rx_statistics = 0x4085fd2c;
esp_test_rx_mu_statistics = 0x4085fd28;
esp_test_tx_statistics_aci_bitmap = 0x4085fd24;
esp_test_tx_statistics = 0x4085fd14;
esp_test_tx_tb_statistics = 0x4085fd04;
esp_test_tx_fail_statistics = 0x4085fca4;
esp_test_mu_print_ru_allocation = 0x4085fca0;
sigb_ru_allocation_user_num = 0x4004ffc8;
sigb_common_ru_allocation = 0x4004ff38;
mu_mimo_special_cfg_user_num_2 = 0x4004fee8;
mu_mimo_special_cfg_user_num_3 = 0x4004fe80;
mu_mimo_special_cfg_user_num_4 = 0x4004fe28;
mu_mimo_special_cfg_user_num_5 = 0x4004fdf0;
mu_mimo_special_cfg_user_num_6 = 0x4004fdd0;
mu_mimo_special_cfg_user_num_7 = 0x4004fdc0;
mu_mimo_special_cfg_user_num_8 = 0x4004fdb8;
esp_test_rx_error_occurs = 0x4085fc9c;
g_pp_tx_pkt_num = 0x4085fc98;
he_max_apep_length = 0x4004fd40;
g_pp_timer_info_ptr = 0x4085fc94;
g_rts_threshold_bytes_ptr = 0x4085fc90;
g_he_max_apep_length_tab_ptr = 0x4085fc8c;

/* ROM function interface esp32c5.rom.eco1.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_pp_eco1
 ***************************************/

/* Functions */
pm_coex_schm_overall_period_get = 0x40001504;
/* pm_coex_pwr_update = 0x40001508; */
ppRemoveHEAMPDUflags = 0x4000150c;
tsf_hal_get_tbtt_interval = 0x40001510;
/* pm_beacon_monitor_tbtt_start = 0x40001514; */
pm_save_tbtt_info = 0x40001518;
/* pm_get_tbtt_count = 0x4000151c; */
tsf_hal_get_time = 0x40001520;
tsf_hal_get_counter_value = 0x40001524;

/* ROM function interface esp32c5.rom.eco2.ld for esp32c5
 *
 *
 * Generated from ./target/esp32c5/interface-esp32c5.yml md5sum 4dfe6ccc311ca3575012c23e3753353c
 *
 * Compatible with ROM where ECO version equal or greater to 2.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */

/***************************************
 Group rom_pp_eco2
 ***************************************/

/* Functions */
/*pm_enable_max_idle_timer = 0x400015b8;*/
pm_beacon_offset_is_enabled = 0x400015bc;
pm_beacon_offset_is_sampling = 0x400015c0;
pm_beacon_offset_add_total_counter = 0x400015c4;
pm_beacon_offset_add_loss_counter = 0x400015c8;
/* pm_beacon_offset_check = 0x400015cc; */
/* pm_beacon_offset_get_average = 0x400015d0; */
/* pm_beacon_offset_get_expect = 0x400015d4; */
/* pm_beacon_offset_get_params = 0x400015d8; */
/* Data (.data, .bss, .rodata) */
s_tbttstart_ptr = 0x4085fc68;
s_pm_beacon_offset_ptr = 0x4085fc64;
s_pm_beacon_offset_config_ptr = 0x4085fc60;

/*
 * SPDX-FileCopyrightText: 2025 Espressif Systems (Shanghai) CO LTD
 *
 * SPDX-License-Identifier: Apache-2.0
 */
/* ROM version variables for esp32c5
 *
 * These addresses should be compatible with any ROM version for this chip.
 *
 * THIS FILE WAS AUTOMATICALLY GENERATED. DO NOT EDIT.
 */
_rom_chip_id = 0x40000010;
_rom_eco_version = 0x40000014;

/* ROM data pointers that the WiFi libraries set up on ECO3 chips.
 * From esp-hal esp-rom-sys/ld/esp32c5/rom/additional.ld.
 */
PROVIDE(s_offchan_tx_progress_in_ptr = 0x4085fc5c);
PROVIDE(s_phy_get_max_pwr_new_ptr = 0x4085fc58);
