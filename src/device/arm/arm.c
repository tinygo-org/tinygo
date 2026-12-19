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

// IPSR holds the active exception number, as __get_IPSR in CMSIS cmsis_gcc.h.
uintptr_t tinygo_arm_get_ipsr() {
    uintptr_t result;
    asm volatile("mrs %0, IPSR" : "=r"(result));
    return result;
}

// ARMv6-M and ARMv8-M Baseline have no BASEPRI, as __set_BASEPRI in CMSIS cmsis_gcc.h.
#if defined(__ARM_ARCH_7M__) || defined(__ARM_ARCH_7EM__) || defined(__ARM_ARCH_8M_MAIN__) || defined(__ARM_ARCH_8_1M_MAIN__)
void tinygo_arm_set_basepri(uintptr_t value) {
    asm volatile(
        "msr BASEPRI, %0"
        :
        : "r"(value)
        : "memory"
    );
}
#endif
