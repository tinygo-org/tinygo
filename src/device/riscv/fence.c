// The memory clobber makes each fence a compiler barrier too, as RISCV_FENCE in
// Linux arch/riscv/include/asm/fence.h and local_flush_icache_all in cacheflush.h.

void tinygo_riscv_fence() {
    asm volatile("fence iorw, iorw" ::: "memory");
}

void tinygo_riscv_fence_i() {
    asm volatile("fence.i" ::: "memory");
}
