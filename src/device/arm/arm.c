#include <stdint.h>

void EnableInterrupts(uintptr_t mask) {
    asm volatile(
        "msr PRIMASK, %0"
        :
        : "r"(mask)
        : "memory"
    );
}

uintptr_t DisableInterrupts() {
    uintptr_t mask;
    asm volatile(
        "mrs %0, PRIMASK\n\t"
        "cpsid i"
        : "=r"(mask)
        :
        : "memory"
    );
	return mask;
}

// The memory clobber makes each barrier a compiler barrier too, as __DSB,
// __ISB and __DMB in CMSIS cmsis_gcc.h.
void tinygo_arm_dsb() {
    asm volatile("dsb 0xF" ::: "memory");
}

void tinygo_arm_isb() {
    asm volatile("isb 0xF" ::: "memory");
}

void tinygo_arm_dmb() {
    asm volatile("dmb 0xF" ::: "memory");
}
