//go:build none

// Ignore the //go:build above. This file is included on macOS for CPU
// profiling. It samples threads with Mach calls like sample(1) does.

#include <stdint.h>
#include <string.h>
#include <time.h>
#include <pthread.h>
#include "cpuprof.h"

// The minimal SDK does not have <mach/mach.h>. These match the xnu headers in
// https://github.com/apple-oss-distributions/xnu/blob/main/osfmk/mach
typedef uint32_t cpuprof_port_t;
extern cpuprof_port_t mach_task_self_;
cpuprof_port_t mach_thread_self(void);
int mach_port_deallocate(cpuprof_port_t task, cpuprof_port_t name);
int vm_deallocate(cpuprof_port_t task, uintptr_t address, uintptr_t size);
int task_threads(cpuprof_port_t task, cpuprof_port_t **threads, uint32_t *count);
int thread_suspend(cpuprof_port_t thread);
int thread_resume(cpuprof_port_t thread);
int thread_get_state(cpuprof_port_t thread, int flavor, uint32_t *state, uint32_t *count);
int thread_info(cpuprof_port_t thread, uint32_t flavor, int32_t *info, uint32_t *count);

struct cpuprof_time_value {
    int32_t seconds, microseconds;
};
struct cpuprof_thread_basic_info {
    struct cpuprof_time_value user_time, system_time;
    int32_t cpu_usage, policy, run_state, flags, suspend_count, sleep_time;
};
#define CPUPROF_THREAD_BASIC_INFO 3
struct cpuprof_thread_identifier_info {
    uint64_t thread_id, thread_handle, dispatch_qaddr;
};
#define CPUPROF_THREAD_IDENTIFIER_INFO 4

#if defined(__aarch64__)
struct cpuprof_thread_state {
    uint64_t x[29], fp, lr, sp, pc;
    uint32_t cpsr, flags;
};
#define CPUPROF_THREAD_STATE 6 // ARM_THREAD_STATE64
#define CPUPROF_PC(s) ((s).pc)
#define CPUPROF_FP(s) ((s).fp)
#define CPUPROF_SP(s) ((s).sp)
#elif defined(__x86_64__)
struct cpuprof_thread_state {
    uint64_t rax, rbx, rcx, rdx, rdi, rsi, rbp, rsp;
    uint64_t r8, r9, r10, r11, r12, r13, r14, r15;
    uint64_t rip, rflags, cs, fs, gs;
};
#define CPUPROF_THREAD_STATE 4 // x86_THREAD_STATE64
#define CPUPROF_PC(s) ((s).rip)
#define CPUPROF_FP(s) ((s).rbp)
#define CPUPROF_SP(s) ((s).rsp)
#else
#error "unsupported architecture"
#endif

// CPU time of each thread at the previous wakeup. Each wakeup fills the other
// table with the live threads, so exited threads drop out.
#define CPUPROF_MAX_THREADS 4096
struct cpuprof_entry {
    uint64_t id;
    uint64_t cpu_ns;
};
static struct cpuprof_entry cpuprof_tables[2][CPUPROF_MAX_THREADS];
static uint16_t cpuprof_used[2][CPUPROF_MAX_THREADS];
static uint32_t cpuprof_nused[2];
static int cpuprof_prev;
// Guards the tables, which exiting threads also use. The sampler never holds
// it while a thread is suspended.
static pthread_mutex_t cpuprof_table_lock = PTHREAD_MUTEX_INITIALIZER;

static pthread_t cpuprof_sampler;
static int cpuprof_running;
static int32_t cpuprof_hz;
// CPU time of the sampler thread, in nanoseconds.
static uint64_t cpuprof_sampler_ns;

static struct cpuprof_entry *cpuprof_lookup(int table, uint64_t id, int insert) {
    struct cpuprof_entry *t = cpuprof_tables[table];
    uint32_t i = (uint32_t)(id * 0x9e3779b97f4a7c15ull >> 52) % CPUPROF_MAX_THREADS;
    for (uint32_t probe = 0; probe < CPUPROF_MAX_THREADS; probe++) {
        if (t[i].id == id) {
            return &t[i];
        }
        if (t[i].id == 0) {
            if (!insert) {
                return NULL;
            }
            t[i].id = id;
            t[i].cpu_ns = 0;
            cpuprof_used[table][cpuprof_nused[table]++] = i;
            return &t[i];
        }
        i = (i + 1) % CPUPROF_MAX_THREADS;
    }
    return NULL;
}

static void cpuprof_clear_table(int table) {
    for (uint32_t i = 0; i < cpuprof_nused[table]; i++) {
        cpuprof_tables[table][cpuprof_used[table][i]].id = 0;
    }
    cpuprof_nused[table] = 0;
}

// The newest CPU time recorded for a thread, or 0 if it was not seen.
static uint64_t cpuprof_last_locked(uint64_t id) {
    struct cpuprof_entry *e = cpuprof_lookup(1 - cpuprof_prev, id, 0);
    if (e == NULL) {
        e = cpuprof_lookup(cpuprof_prev, id, 0);
    }
    return e != NULL ? e->cpu_ns : 0;
}

// Record the CPU time of a thread and return the CPU time since it was last
// recorded, or 0 if the table is full. A thread not seen before is new, so all
// its time counts.
static uint64_t cpuprof_update(uint64_t id, uint64_t cpu_ns) {
    pthread_mutex_lock(&cpuprof_table_lock);
    uint64_t last = cpuprof_last_locked(id);
    struct cpuprof_entry *now = cpuprof_lookup(1 - cpuprof_prev, id, 1);
    if (now != NULL) {
        // Another thread may have stored a newer time since cpu_ns was read.
        now->cpu_ns = cpu_ns > last ? cpu_ns : last;
    }
    pthread_mutex_unlock(&cpuprof_table_lock);
    return now != NULL && cpu_ns > last ? cpu_ns - last : 0;
}

static uint64_t cpuprof_time_ns(struct cpuprof_time_value user, struct cpuprof_time_value sys) {
    return ((uint64_t)user.seconds + sys.seconds) * 1000000000ull +
           ((uint64_t)user.microseconds + sys.microseconds) * 1000ull;
}

// Sample a thread if it used CPU time since the last wakeup. With record set
// to 0 only note its CPU time.
static void cpuprof_sample_thread(cpuprof_port_t thread, int record) {
    struct cpuprof_thread_identifier_info ident;
    uint32_t count = sizeof(ident) / sizeof(uint32_t);
    if (thread_info(thread, CPUPROF_THREAD_IDENTIFIER_INFO, (int32_t *)&ident, &count) != 0) {
        return;
    }
    struct cpuprof_thread_basic_info basic;
    count = sizeof(basic) / sizeof(uint32_t);
    if (thread_info(thread, CPUPROF_THREAD_BASIC_INFO, (int32_t *)&basic, &count) != 0) {
        return;
    }
    uint64_t delta = cpuprof_update(ident.thread_id, cpuprof_time_ns(basic.user_time, basic.system_time));
    if (!record || delta == 0) {
        return;
    }
    // This takes the pthread list lock, so do it before suspending. Nothing
    // that could take a lock the thread holds is called while it is suspended.
    uintptr_t lo = 0, hi = 0;
    pthread_t pt = pthread_from_mach_thread_np(thread);
    if (pt != NULL) {
        hi = (uintptr_t)pthread_get_stackaddr_np(pt);
        lo = hi - pthread_get_stacksize_np(pt);
    }

    if (thread_suspend(thread) != 0) {
        cpuprof_drop(delta);
        return;
    }
    struct cpuprof_thread_state state;
    count = sizeof(state) / sizeof(uint32_t);
    if (thread_get_state(thread, CPUPROF_THREAD_STATE, (uint32_t *)&state, &count) != 0) {
        thread_resume(thread);
        cpuprof_drop(delta);
        return;
    }
    uintptr_t sp = CPUPROF_SP(state);
    uintptr_t pcs[CPUPROF_MAX_DEPTH];
    uintptr_t n = cpuprof_walk(CPUPROF_PC(state), CPUPROF_FP(state), sp > lo ? sp : lo, hi, pcs);
    thread_resume(thread);
    cpuprof_add(pcs, n, delta);
}

static void cpuprof_record_exit(uintptr_t fn) {
    cpuprof_port_t self = mach_thread_self();
    struct cpuprof_thread_identifier_info ident;
    struct cpuprof_thread_basic_info basic;
    uint32_t count = sizeof(ident) / sizeof(uint32_t);
    int ok = thread_info(self, CPUPROF_THREAD_IDENTIFIER_INFO, (int32_t *)&ident, &count) == 0;
    count = sizeof(basic) / sizeof(uint32_t);
    ok = ok && thread_info(self, CPUPROF_THREAD_BASIC_INFO, (int32_t *)&basic, &count) == 0;
    mach_port_deallocate(mach_task_self_, self);
    if (!ok) {
        return;
    }
    uint64_t delta = cpuprof_update(ident.thread_id, cpuprof_time_ns(basic.user_time, basic.system_time));
    if (delta > 0) {
        cpuprof_add(&fn, 1, delta);
    }
}

// Called by every goroutine thread before it exits. Its CPU time since the
// last wakeup goes to its entry function, so short threads are still counted.
// The main thread passes 0 and is not recorded.
void tinygo_cpuprof_thread_exit(uintptr_t fn) {
    if (fn == 0) {
        return;
    }
    if (cpuprof_enter()) {
        cpuprof_record_exit(fn);
        cpuprof_leave();
    }
}

static void cpuprof_sample_all(int record) {
    cpuprof_port_t task = mach_task_self_;
    cpuprof_port_t self = mach_thread_self();
    cpuprof_port_t *threads;
    uint32_t count;
    if (task_threads(task, &threads, &count) == 0) {
        for (uint32_t i = 0; i < count; i++) {
            if (threads[i] != self) {
                cpuprof_sample_thread(threads[i], record);
            }
            mach_port_deallocate(task, threads[i]);
        }
        vm_deallocate(task, (uintptr_t)threads, count * sizeof(*threads));
    }
    pthread_mutex_lock(&cpuprof_table_lock);
    cpuprof_clear_table(cpuprof_prev);
    cpuprof_prev = 1 - cpuprof_prev;
    pthread_mutex_unlock(&cpuprof_table_lock);

    struct cpuprof_thread_basic_info basic;
    uint32_t n = sizeof(basic) / sizeof(uint32_t);
    if (thread_info(self, CPUPROF_THREAD_BASIC_INFO, (int32_t *)&basic, &n) == 0) {
        cpuprof_sampler_ns = cpuprof_time_ns(basic.user_time, basic.system_time);
    }
    mach_port_deallocate(task, self);
}

static void *cpuprof_loop(void *arg) {
    // Exiting threads only record samples once the CPU time of the threads
    // that were already running is known.
    cpuprof_sample_all(0);
    cpuprof_set_recording(1);
    long period = 1000000000 / cpuprof_hz;
    struct timespec interval = { period / 1000000000, period % 1000000000 };
    while (__atomic_load_n(&cpuprof_running, __ATOMIC_ACQUIRE)) {
        nanosleep(&interval, NULL);
        cpuprof_sample_all(1);
    }
    return NULL;
}

// Start sampling hz times per second with room for the given number of
// distinct stacks. Returns 0 on failure.
int tinygo_cpuprof_start(int32_t hz, uint32_t stacks) {
    if (!cpuprof_reset(stacks)) {
        return 0;
    }
    cpuprof_hz = hz;
    cpuprof_clear_table(0);
    cpuprof_clear_table(1);
    cpuprof_sampler_ns = 0;
    cpuprof_begin();
    __atomic_store_n(&cpuprof_running, 1, __ATOMIC_SEQ_CST);
    if (pthread_create(&cpuprof_sampler, NULL, cpuprof_loop, NULL) != 0) {
        __atomic_store_n(&cpuprof_running, 0, __ATOMIC_SEQ_CST);
        return 0;
    }
    return 1;
}

void tinygo_cpuprof_stop(void) {
    __atomic_store_n(&cpuprof_running, 0, __ATOMIC_SEQ_CST);
    pthread_join(cpuprof_sampler, NULL);
    cpuprof_set_recording(0);
    cpuprof_end(cpuprof_sampler_ns);
}

// From <mach-o/loader.h>, which the minimal SDK does not have.
// https://github.com/apple-oss-distributions/xnu/blob/main/EXTERNAL_HEADERS/mach-o/loader.h
struct cpuprof_mach_header_64 {
    uint32_t magic, cputype, cpusubtype, filetype, ncmds, sizeofcmds, flags, reserved;
};
struct cpuprof_load_command {
    uint32_t cmd, cmdsize;
};
struct cpuprof_segment_command_64 {
    uint32_t cmd, cmdsize;
    char segname[16];
    uint64_t vmaddr, vmsize;
};
#define CPUPROF_LC_SEGMENT_64 0x19

// From <mach-o/dyld.h>, which the minimal SDK does not have.
int _NSGetExecutablePath(char *buf, uint32_t *bufsize);

// Defined by the linker at the start of the executable's __TEXT segment.
extern const struct cpuprof_mach_header_64 _mh_execute_header;

// Return the address range of the executable's __TEXT segment after ASLR.
void tinygo_cpuprof_text(uintptr_t *start, uintptr_t *end) {
    const struct cpuprof_mach_header_64 *mh = &_mh_execute_header;
    *start = (uintptr_t)mh;
    *end = *start;
    const char *p = (const char *)(mh + 1);
    for (uint32_t i = 0; i < mh->ncmds; i++) {
        const struct cpuprof_load_command *lc = (const void *)p;
        if (lc->cmd == CPUPROF_LC_SEGMENT_64) {
            const struct cpuprof_segment_command_64 *seg = (const void *)p;
            if (strncmp(seg->segname, "__TEXT", 16) == 0) {
                *end = *start + seg->vmsize;
                return;
            }
        }
        p += lc->cmdsize;
    }
}

// Write the path of the executable to buf. Returns its length or 0.
uint32_t tinygo_cpuprof_executable(char *buf, uint32_t size) {
    if (_NSGetExecutablePath(buf, &size) != 0) {
        return 0;
    }
    return strlen(buf);
}

// From <dlfcn.h>, which the minimal SDK does not have.
typedef struct {
    const char *dli_fname;
    void *dli_fbase;
    const char *dli_sname;
    void *dli_saddr;
} cpuprof_dl_info;
int dladdr(const void *addr, cpuprof_dl_info *info);

// Look up the library and symbol containing pc. Returns 0 if not found.
int tinygo_cpuprof_dladdr(uintptr_t pc, const char **lib, uintptr_t *base, const char **sym) {
    cpuprof_dl_info info = { 0 };
    if (dladdr((const void *)pc, &info) == 0) {
        return 0;
    }
    *lib = info.dli_fname;
    *base = (uintptr_t)info.dli_fbase;
    *sym = info.dli_sname;
    return 1;
}
