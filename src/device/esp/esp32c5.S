// Minimal bootloader for the ESP32-C5. It maps the flash and then continues
// with the generic RISC-V initialization code, which calls runtime.main.
// It is in assembly so that it runs from IRAM and does not call into IROM.
//
// The ESP32-C5 has a unified IRAM/DRAM address space at 0x40800000, and one
// flash window at 0x42000000 for code and read-only data.

.section .init
.global call_start_cpu0
.type call_start_cpu0,@function
call_start_cpu0:
    // Reset the MMU, see bootloader_reset_mmu in ESP-IDF.
    call Cache_Suspend_Cache
    mv s0, a0 // autoload value
    call Cache_Invalidate_All
    call Cache_MMU_Init

    // Map the first 16MB of flash 1:1 at 0x42000000.
    // Cache_MSPI_MMU_Set(0, 0, 0x42000000, 0, 64, 256, 0)
    li a0, 0              // sensitive: no flash encryption
    li a1, 0              // ext_ram: MMU_ACCESS_FLASH
    li a2, 0x42000000     // vaddr
    li a3, 0              // paddr
    li a4, 64             // psize in kilobytes
    li a5, 256            // num pages
    li a6, 0              // fixed
    call Cache_MSPI_MMU_Set

    mv a0, s0
    call Cache_Resume_Cache

    j _start

.section .text.exception_vectors
.global _vector_table
.type _vector_table,@function

_vector_table:

    .option push
    .option norvc

    .rept 32
    j handleInterruptASM            /* interrupt handler */
    .endr

    .option pop

.size _vector_table, .-_vector_table
