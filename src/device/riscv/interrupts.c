#include <stdint.h>

// MIE is bit 3 of mstatus, RISC-V privileged spec section 3.1.6.1.
#define MSTATUS_MIE 8

uintptr_t DisableInterrupts() {
    uintptr_t mask;
    asm volatile(
        "csrrci %0, mstatus, %1"
        : "=r"(mask)
        : "i"(MSTATUS_MIE)
        : "memory"
    );
    return mask;
}

void EnableInterrupts(uintptr_t mask) {
    asm volatile(
        "csrs mstatus, %0"
        :
        : "r"(mask & MSTATUS_MIE)
        : "memory"
    );
}
