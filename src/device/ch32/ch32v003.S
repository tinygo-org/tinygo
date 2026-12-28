// The vector table is at address 0, where the chip starts after a reset.
// Entry 0 is an instruction. The other entries are handler addresses.
.section .vectors, "a", @progbits
.global  tinygo_ch32_vectors
.type    tinygo_ch32_vectors, @object
tinygo_ch32_vectors:
.option push
.option norvc
    j       _start
.option pop
.rept 38
    .word   handleInterruptASM
.endr
