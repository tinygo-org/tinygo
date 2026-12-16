#include <stdint.h>

// SREG is I/O address 0x3f, see SREG in avr-libc include/avr/common.h.
// https://github.com/avrdudes/avr-libc/blob/main/include/avr/common.h

void EnableInterrupts(uint8_t sreg) {
    asm volatile(
        "out 0x3f, %0"
        :
        : "r"(sreg)
        : "memory"
    );
}

uint8_t DisableInterrupts() {
    uint8_t sreg;
    asm volatile(
        "in %0, 0x3f\n\t"
        "cli"
        : "=r"(sreg)
        :
        : "memory"
    );
    return sreg;
}

// The memory clobber makes each statement a compiler barrier, as sei, cli and
// sleep_cpu in avr-libc include/avr/interrupt.h and include/avr/sleep.h.
void tinygo_avr_cli() {
    asm volatile("cli" ::: "memory");
}

void tinygo_avr_sei() {
    asm volatile("sei" ::: "memory");
}

void tinygo_avr_sleep() {
    asm volatile("sleep" ::: "memory");
}

// The instruction after sei executes before any pending interrupt. Thus no
// interrupt can occur between sei and sleep.
void tinygo_avr_sei_sleep() {
    asm volatile("sei\n\tsleep" ::: "memory");
}

void tinygo_avr_sei_sleep_cli() {
    asm volatile("sei\n\tsleep\n\tcli" ::: "memory");
}
