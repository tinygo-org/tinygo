//go:build none

// Ignore the //go:build above. This file is included on macOS and Linux for
// CPU profiling, with the sampling in cpuprof_darwin.c and cpuprof_linux.c.

#include <stdint.h>
#include <pthread.h> // sched_yield, as the macOS minimal SDK has no sched.h
#include <sys/mman.h>
#include <sys/resource.h>
#include "cpuprof.h"

// Linux has CPU profiling only on these architectures.
#if defined(__aarch64__) || defined(__x86_64__)

uintptr_t cpuprof_walk(uintptr_t pc, uintptr_t fp, uintptr_t lo, uintptr_t hi, uintptr_t *pcs) {
    uintptr_t n = 0;
    pcs[n++] = pc & CPUPROF_ADDR_MASK;
    while (n < CPUPROF_MAX_DEPTH && fp >= lo && fp + 2 * sizeof(uintptr_t) <= hi &&
           (fp & (sizeof(uintptr_t) - 1)) == 0) {
        uintptr_t next = ((uintptr_t *)fp)[0];
        uintptr_t ret = ((uintptr_t *)fp)[1] & CPUPROF_ADDR_MASK;
        if (ret == 0) {
            break;
        }
        pcs[n++] = ret;
        if (next <= fp) {
            break;
        }
        fp = next;
    }
    return n;
}

// Each entry of the stack table is these words, followed by the PCs, leaf
// first. Runtime/pprof reads the entries in the same layout.
#define CPUPROF_STATE 0
#define CPUPROF_HASH 1
#define CPUPROF_N 2
#define CPUPROF_COUNT 3
#define CPUPROF_NS 4
#define CPUPROF_PCS 5
#define CPUPROF_ENTRY_WORDS (CPUPROF_PCS + CPUPROF_MAX_DEPTH)

// Entry states. An entry is only filled in once, so a full entry never changes
// its stack.
#define CPUPROF_EMPTY 0
#define CPUPROF_FILLING 1
#define CPUPROF_FULL 2

// How many entries to try before dropping a sample.
#define CPUPROF_MAX_PROBES 64

// A fresh mapping for each profile, so that clearing it is free.
static uintptr_t *cpuprof_table;
static size_t cpuprof_table_bytes;
static uint32_t cpuprof_table_mask;

static uint32_t cpuprof_dropped;
static uint64_t cpuprof_dropped_ns;
static uint64_t cpuprof_sampled_ns;
static int cpuprof_recording;
static uint32_t cpuprof_writers;

// Process CPU time at start and stop, and CPU time of the sampler thread, in
// nanoseconds.
static uint64_t cpuprof_start_ns;
static uint64_t cpuprof_stop_ns;
static uint64_t cpuprof_sampler_ns;

int cpuprof_reset(uint32_t stacks) {
    // Round up to a power of two for the mask.
    uint32_t size = 1;
    while (size < stacks) {
        size <<= 1;
    }
    if (cpuprof_table != NULL) {
        munmap(cpuprof_table, cpuprof_table_bytes);
        cpuprof_table = NULL;
    }
    size_t bytes = (size_t)size * CPUPROF_ENTRY_WORDS * sizeof(uintptr_t);
    void *p = mmap(NULL, bytes, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
    if (p == MAP_FAILED) {
        return 0;
    }
    cpuprof_table = p;
    cpuprof_table_bytes = bytes;
    cpuprof_table_mask = size - 1;
    __atomic_store_n(&cpuprof_dropped, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&cpuprof_dropped_ns, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&cpuprof_sampled_ns, 0, __ATOMIC_RELAXED);
    cpuprof_sampler_ns = 0;
    return 1;
}

static uintptr_t cpuprof_hash(const uintptr_t *pcs, uintptr_t n) {
    uint64_t h = 0xcbf29ce484222325ull;
    for (uintptr_t i = 0; i < n; i++) {
        h = (h ^ pcs[i]) * 0x100000001b3ull;
    }
    h ^= h >> 29;
    // 0 is not used, so that it does not match an entry being filled.
    return h != 0 ? h : 1;
}

static int cpuprof_same(const uintptr_t *e, uintptr_t hash, const uintptr_t *pcs, uintptr_t n) {
    if (e[CPUPROF_HASH] != hash || e[CPUPROF_N] != n) {
        return 0;
    }
    for (uintptr_t i = 0; i < n; i++) {
        if (e[CPUPROF_PCS + i] != pcs[i]) {
            return 0;
        }
    }
    return 1;
}

void cpuprof_add(const uintptr_t *pcs, uintptr_t n, uint64_t ns) {
    uintptr_t hash = cpuprof_hash(pcs, n);
    uint32_t i = (uint32_t)hash & cpuprof_table_mask;
    for (int probe = 0; probe < CPUPROF_MAX_PROBES; probe++) {
        uintptr_t *e = cpuprof_table + (uintptr_t)i * CPUPROF_ENTRY_WORDS;
        uintptr_t state = __atomic_load_n(&e[CPUPROF_STATE], __ATOMIC_ACQUIRE);
        if (state == CPUPROF_EMPTY) {
            uintptr_t empty = CPUPROF_EMPTY;
            if (__atomic_compare_exchange_n(&e[CPUPROF_STATE], &empty, CPUPROF_FILLING, 0,
                                            __ATOMIC_ACQUIRE, __ATOMIC_ACQUIRE)) {
                e[CPUPROF_HASH] = hash;
                e[CPUPROF_N] = n;
                for (uintptr_t j = 0; j < n; j++) {
                    e[CPUPROF_PCS + j] = pcs[j];
                }
                __atomic_store_n(&e[CPUPROF_STATE], CPUPROF_FULL, __ATOMIC_RELEASE);
            } else {
                state = empty;
            }
        }
        // Do not wait for an entry being filled, its writer may be the code a
        // signal interrupted. Runtime/pprof merges repeated stacks.
        if (state != CPUPROF_FILLING && cpuprof_same(e, hash, pcs, n)) {
            __atomic_fetch_add(&e[CPUPROF_COUNT], 1, __ATOMIC_RELAXED);
            __atomic_fetch_add(&e[CPUPROF_NS], ns, __ATOMIC_RELAXED);
            __atomic_fetch_add(&cpuprof_sampled_ns, ns, __ATOMIC_RELAXED);
            return;
        }
        i = (i + 1) & cpuprof_table_mask;
    }
    cpuprof_drop(ns);
}

void cpuprof_drop(uint64_t ns) {
    __atomic_fetch_add(&cpuprof_dropped, 1, __ATOMIC_RELAXED);
    __atomic_fetch_add(&cpuprof_dropped_ns, ns, __ATOMIC_RELAXED);
}

int cpuprof_enter(void) {
    if (!__atomic_load_n(&cpuprof_recording, __ATOMIC_RELAXED)) {
        return 0;
    }
    // Register before checking, so that stopping either waits for this writer
    // or this writer sees that recording stopped.
    __atomic_fetch_add(&cpuprof_writers, 1, __ATOMIC_SEQ_CST);
    if (__atomic_load_n(&cpuprof_recording, __ATOMIC_SEQ_CST)) {
        return 1;
    }
    __atomic_fetch_sub(&cpuprof_writers, 1, __ATOMIC_RELEASE);
    return 0;
}

void cpuprof_leave(void) {
    __atomic_fetch_sub(&cpuprof_writers, 1, __ATOMIC_RELEASE);
}

void cpuprof_set_recording(int on) {
    __atomic_store_n(&cpuprof_recording, on, __ATOMIC_SEQ_CST);
    if (!on) {
        while (__atomic_load_n(&cpuprof_writers, __ATOMIC_ACQUIRE) != 0) {
            sched_yield();
        }
    }
}

static uint64_t cpuprof_process_ns(void) {
    struct rusage ru;
    if (getrusage(RUSAGE_SELF, &ru) != 0) {
        return 0;
    }
    return ((uint64_t)ru.ru_utime.tv_sec + ru.ru_stime.tv_sec) * 1000000000ull +
           ((uint64_t)ru.ru_utime.tv_usec + ru.ru_stime.tv_usec) * 1000ull;
}

void cpuprof_begin(void) {
    cpuprof_start_ns = cpuprof_process_ns();
}

void cpuprof_end(uint64_t sampler_ns) {
    cpuprof_sampler_ns = sampler_ns;
    cpuprof_stop_ns = cpuprof_process_ns();
}

// Return the stack table, its number of entries and the words per entry. Only
// call this after profiling stopped.
uintptr_t *tinygo_cpuprof_stacks(uint32_t *entries, uint32_t *entryWords) {
    *entries = cpuprof_table != NULL ? cpuprof_table_mask + 1 : 0;
    *entryWords = CPUPROF_ENTRY_WORDS;
    return cpuprof_table;
}

// Return CPU time no sample covers: threads that ran between samples, the
// sampler thread, and samples that were dropped.
void tinygo_cpuprof_unsampled(uint64_t *unattributed_ns, uint64_t *sampler_ns, uint32_t *dropped, uint64_t *dropped_ns) {
    uint64_t total = cpuprof_stop_ns > cpuprof_start_ns ? cpuprof_stop_ns - cpuprof_start_ns : 0;
    uint64_t lost = __atomic_load_n(&cpuprof_dropped_ns, __ATOMIC_RELAXED);
    uint64_t covered = __atomic_load_n(&cpuprof_sampled_ns, __ATOMIC_RELAXED) + cpuprof_sampler_ns + lost;
    *unattributed_ns = total > covered ? total - covered : 0;
    *sampler_ns = cpuprof_sampler_ns;
    *dropped = __atomic_load_n(&cpuprof_dropped, __ATOMIC_RELAXED);
    *dropped_ns = lost;
}

#endif
