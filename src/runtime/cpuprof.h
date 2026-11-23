// The parts of the CPU profiler shared by macOS and Linux, in cpuprof.c.
// Recording samples only uses atomics, so signal handlers can do it.

#include <stdint.h>

#define CPUPROF_MAX_DEPTH 64

// User space addresses fit in 47 bits on macOS and 48 bits on Linux. Masking
// also strips pointer authentication bits.
#if __APPLE__
#define CPUPROF_ADDR_MASK ((((uintptr_t)1) << 47) - 1)
#else
#define CPUPROF_ADDR_MASK ((((uintptr_t)1) << 48) - 1)
#endif

// Walk the frame pointers from pc and fp, within the stack from lo to hi, and
// store at most CPUPROF_MAX_DEPTH PCs, leaf first. Returns the number of PCs.
uintptr_t cpuprof_walk(uintptr_t pc, uintptr_t fp, uintptr_t lo, uintptr_t hi, uintptr_t *pcs);

// Clear the samples of an earlier profile and make room for the given number
// of distinct stacks. Returns 0 on failure.
int cpuprof_reset(uint32_t stacks);

// Add a sample of ns nanoseconds of CPU time. Samples with the same stack are
// merged. If there is no room the sample is counted as dropped.
void cpuprof_add(const uintptr_t *pcs, uintptr_t n, uint64_t ns);

// Count a sample of ns nanoseconds that could not be recorded.
void cpuprof_drop(uint64_t ns);

// Writers other than the macOS sampler thread call cpuprof_enter before adding
// samples. If it returns 1, they must call cpuprof_leave when done.
int cpuprof_enter(void);
void cpuprof_leave(void);

// Start or stop accepting samples from cpuprof_enter. Stopping waits for
// writers that are still adding samples.
void cpuprof_set_recording(int on);

// Note the process CPU time when profiling starts and stops. sampler_ns is the
// CPU time used by a sampler thread, if any.
void cpuprof_begin(void);
void cpuprof_end(uint64_t sampler_ns);
