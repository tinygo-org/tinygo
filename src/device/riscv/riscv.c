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

// The memory clobber makes each fence a compiler barrier too, as RISCV_FENCE in
// Linux arch/riscv/include/asm/fence.h and local_flush_icache_all in cacheflush.h.

void tinygo_riscv_fence() {
    asm volatile("fence iorw, iorw" ::: "memory");
}

void tinygo_riscv_fence_i() {
    asm volatile("fence.i" ::: "memory");
}
