#include <stdint.h>

// PRIMASK exists on the M profile only.
#if defined(__ARM_ARCH_PROFILE) && __ARM_ARCH_PROFILE == 'M'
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
#elif __ARM_ARCH >= 6
// The CPSR I bit masks IRQs. ARMv7-A ARM B1.3.3, ARM1176JZF-S TRM 2.10.
void EnableInterrupts(uintptr_t mask) {
    if ((mask & (1 << 7)) == 0) {
        asm volatile("cpsie i" ::: "memory");
    }
}

uintptr_t DisableInterrupts() {
    uintptr_t mask;
    asm volatile(
        "mrs %0, cpsr\n\t"
        "cpsid i"
        : "=r"(mask)
        :
        : "memory"
    );
    return mask;
}

uintptr_t tinygo_arm_get_cpsr() {
    uintptr_t cpsr;
    asm volatile("mrs %0, cpsr" : "=r"(cpsr));
    return cpsr;
}
#endif

// The memory clobber makes each barrier a compiler barrier too, as __DSB,
// __ISB and __DMB in CMSIS cmsis_gcc.h.
// ARMv6 before ARMv6-M has CP15 barriers only. ARM1176JZF-S TRM 3.2.22.
#if __ARM_ARCH == 6 && !defined(__ARM_ARCH_6M__)
void tinygo_arm_dsb() {
    asm volatile("mcr p15, 0, %0, c7, c10, 4" :: "r"(0) : "memory");
}

void tinygo_arm_isb() {
    asm volatile("mcr p15, 0, %0, c7, c5, 4" :: "r"(0) : "memory");
}

void tinygo_arm_dmb() {
    asm volatile("mcr p15, 0, %0, c7, c10, 5" :: "r"(0) : "memory");
}
#else
void tinygo_arm_dsb() {
    asm volatile("dsb 0xF" ::: "memory");
}

void tinygo_arm_isb() {
    asm volatile("isb 0xF" ::: "memory");
}

void tinygo_arm_dmb() {
    asm volatile("dmb 0xF" ::: "memory");
}
#endif

// CP15 cache maintenance for ARMv6 and the A and R profiles.
// ARMv7-A ARM B4.2.1, ARM1176JZF-S TRM 3.2.22.
#if !defined(__ARM_ARCH_PROFILE) || __ARM_ARCH_PROFILE != 'M'
// 32 bytes is the smallest D-cache line of these cores.
#define TINYGO_ARM_DCACHE_STEP 32

void tinygo_arm_invalidate_icache() {
#if __ARM_ARCH == 6
    // ARM1176 erratum 411920: one invalidate can fail. Same workaround as
    // v6_flush_icache_all in Linux arch/arm/mm/cache-v6.S.
    uintptr_t cpsr;
    asm volatile(
        "mrs %0, cpsr\n"
        "cpsid if\n"
        "mcr p15, 0, %1, c7, c5, 0\n"
        "mcr p15, 0, %1, c7, c5, 0\n"
        "mcr p15, 0, %1, c7, c5, 0\n"
        "mcr p15, 0, %1, c7, c5, 0\n"
        "msr cpsr_c, %0\n"
        ".rept 11\n"
        "nop\n"
        ".endr\n"
        : "=&r"(cpsr) : "r"(0) : "memory");
#else
    asm volatile("mcr p15, 0, %0, c7, c5, 0" :: "r"(0) : "memory");
    asm volatile("mcr p15, 0, %0, c7, c5, 6" :: "r"(0) : "memory");
#endif
    tinygo_arm_dsb();
    tinygo_arm_isb();
}

void tinygo_arm_clean_dcache(uintptr_t addr, uintptr_t size) {
    for (uintptr_t a = addr & ~(uintptr_t)(TINYGO_ARM_DCACHE_STEP - 1); a < addr + size; a += TINYGO_ARM_DCACHE_STEP) {
        asm volatile("mcr p15, 0, %0, c7, c10, 1" :: "r"(a) : "memory");
    }
    tinygo_arm_dsb();
}

void tinygo_arm_invalidate_dcache(uintptr_t addr, uintptr_t size) {
    for (uintptr_t a = addr & ~(uintptr_t)(TINYGO_ARM_DCACHE_STEP - 1); a < addr + size; a += TINYGO_ARM_DCACHE_STEP) {
        asm volatile("mcr p15, 0, %0, c7, c6, 1" :: "r"(a) : "memory");
    }
    tinygo_arm_dsb();
}
#endif

#if defined(__ARM_ARCH_PROFILE) && __ARM_ARCH_PROFILE == 'M'
// IPSR holds the active exception number, as __get_IPSR in CMSIS cmsis_gcc.h.
uintptr_t tinygo_arm_get_ipsr() {
    uintptr_t result;
    asm volatile("mrs %0, IPSR" : "=r"(result));
    return result;
}
#endif

#if __ARM_ARCH >= 7 && (!defined(__ARM_ARCH_PROFILE) || __ARM_ARCH_PROFILE != 'M')
uintptr_t tinygo_arm_get_mpidr() {
    uintptr_t result;
    asm volatile("mrc p15, 0, %0, c0, c0, 5" : "=r"(result));
    return result;
}

void tinygo_arm_yield() {
    asm volatile("yield" ::: "memory");
}
#endif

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

#if defined(__ARM_ARCH_8M_MAIN__) || defined(__ARM_ARCH_8_1M_MAIN__)
void tinygo_arm_set_psplim(uintptr_t value) {
    asm volatile(
        "msr PSPLIM, %0"
        :
        : "r"(value)
        : "memory"
    );
}
#endif
