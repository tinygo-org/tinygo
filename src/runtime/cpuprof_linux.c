//go:build none

// Ignore the //go:build above. This file is included on Linux for CPU
// profiling. Each thread gets a CPU time timer that sends it SIGPROF.

#define _GNU_SOURCE
#include <stdint.h>
#include <string.h>
#include <stdlib.h>
#include <signal.h>
#include <time.h>
#include <unistd.h>
#include <fcntl.h>
#include <pthread.h>
#include <sched.h>
#include <sys/syscall.h>
#include <ucontext.h>
#include "cpuprof.h"

#if defined(__aarch64__) || defined(__x86_64__)

// glibc does not name the thread ID field of struct sigevent, only the kernel
// headers do.
#ifndef sigev_notify_thread_id
#define sigev_notify_thread_id _sigev_un._tid
#endif

static uintptr_t cpuprof_period_ns;

// The SIGPROF action from before profiling started.
static struct sigaction cpuprof_old_action;

// Highest address of the current thread's stack, or 0 if not known.
static __thread uintptr_t cpuprof_stack_hi;

// The timer of each thread, while profiling.
#define CPUPROF_MAX_TIMERS 4096
static pthread_mutex_t cpuprof_lock = PTHREAD_MUTEX_INITIALIZER;
// Written with cpuprof_lock held, read without it to skip the lock.
static int cpuprof_active;
// Timers are made with system calls, as TinyGo's musl does not build
// timer_create, and use kernel timer IDs.
static struct {
    pid_t tid;
    int timer;
    uint64_t base_ns; // thread CPU time when the timer was made
} cpuprof_timers[CPUPROF_MAX_TIMERS];
static int cpuprof_ntimers;

static void cpuprof_handler(int sig, siginfo_t *info, void *context) {
    if (!cpuprof_enter()) {
        return;
    }
    ucontext_t *uc = context;
#if defined(__aarch64__)
    uintptr_t pc = uc->uc_mcontext.pc;
    uintptr_t fp = uc->uc_mcontext.regs[29];
    uintptr_t sp = uc->uc_mcontext.sp;
#elif defined(__x86_64__)
    uintptr_t pc = uc->uc_mcontext.gregs[REG_RIP];
    uintptr_t fp = uc->uc_mcontext.gregs[REG_RBP];
    uintptr_t sp = uc->uc_mcontext.gregs[REG_RSP];
#else
#error "unsupported architecture"
#endif

    // Only follow frame records between the stack pointer and the stack top.
    uintptr_t pcs[CPUPROF_MAX_DEPTH];
    uintptr_t n = cpuprof_walk(pc, fp, sp, cpuprof_stack_hi, pcs);
    cpuprof_add(pcs, n, cpuprof_period_ns);
    cpuprof_leave();
}

// The CPU time clock of a thread, as glibc's pthread_getcpuclockid makes it.
// https://github.com/torvalds/linux/blob/master/include/linux/posix-timers_types.h
static clockid_t cpuprof_thread_clock(pid_t tid) {
    return (clockid_t)((~(uint32_t)tid << 3) | 6);
}

// Give a thread a timer that sends it SIGPROF as it uses CPU time.
static void cpuprof_add_timer_locked(pid_t tid) {
    for (int i = 0; i < cpuprof_ntimers; i++) {
        if (cpuprof_timers[i].tid == tid) {
            return;
        }
    }
    if (cpuprof_ntimers >= CPUPROF_MAX_TIMERS) {
        return;
    }
    struct sigevent sev;
    memset(&sev, 0, sizeof(sev));
    sev.sigev_notify = SIGEV_THREAD_ID;
    sev.sigev_signo = SIGPROF;
    sev.sigev_notify_thread_id = tid;
    int timer;
    if (syscall(SYS_timer_create, cpuprof_thread_clock(tid), &sev, &timer) != 0) {
        return;
    }
    struct timespec cpu;
    if (clock_gettime(cpuprof_thread_clock(tid), &cpu) != 0) {
        syscall(SYS_timer_delete, timer);
        return;
    }
    struct itimerspec its;
    memset(&its, 0, sizeof(its));
    its.it_interval.tv_nsec = cpuprof_period_ns;
    its.it_value.tv_nsec = cpuprof_period_ns;
    if (syscall(SYS_timer_settime, timer, 0, &its, NULL) != 0) {
        syscall(SYS_timer_delete, timer);
        return;
    }
    cpuprof_timers[cpuprof_ntimers].tid = tid;
    cpuprof_timers[cpuprof_ntimers].timer = timer;
    cpuprof_timers[cpuprof_ntimers].base_ns = (uint64_t)cpu.tv_sec * 1000000000ull + cpu.tv_nsec;
    cpuprof_ntimers++;
}

// Give every thread of the process a timer. TinyGo's musl does not build
// opendir, so read the directory with getdents64. See getdents(2).
static void cpuprof_add_timers_locked(void) {
    int fd = open("/proc/self/task", O_RDONLY | O_DIRECTORY);
    if (fd < 0) {
        return;
    }
    char buf[4096];
    long n;
    while ((n = syscall(SYS_getdents64, fd, buf, sizeof(buf))) > 0) {
        for (long pos = 0; pos < n;) {
            // struct linux_dirent64 is d_ino, d_off, d_reclen, d_type, d_name.
            unsigned short reclen;
            memcpy(&reclen, buf + pos + 16, sizeof(reclen));
            pid_t tid = atoi(buf + pos + 19);
            if (tid > 0) {
                cpuprof_add_timer_locked(tid);
            }
            pos += reclen;
        }
    }
    close(fd);
}

// Called by every goroutine thread when it starts, and for the main thread.
void tinygo_cpuprof_thread_start(void) {
    pthread_attr_t attr;
    if (pthread_getattr_np(pthread_self(), &attr) == 0) {
        void *addr;
        size_t size;
        if (pthread_attr_getstack(&attr, &addr, &size) == 0) {
            cpuprof_stack_hi = (uintptr_t)addr + size;
        }
        pthread_attr_destroy(&attr);
    }
    // A thread that starts before profiling does is found in /proc.
    if (!__atomic_load_n(&cpuprof_active, __ATOMIC_SEQ_CST)) {
        return;
    }
    pthread_mutex_lock(&cpuprof_lock);
    if (__atomic_load_n(&cpuprof_active, __ATOMIC_SEQ_CST)) {
        cpuprof_add_timer_locked(gettid());
    }
    pthread_mutex_unlock(&cpuprof_lock);
}

// Called by every goroutine thread before it exits. Its CPU time since the
// last expiry goes to its entry function, so short threads are still counted.
// The main thread passes 0 and only has its timer removed.
void tinygo_cpuprof_thread_exit(uintptr_t fn) {
    if (!__atomic_load_n(&cpuprof_active, __ATOMIC_SEQ_CST)) {
        return;
    }
    pthread_mutex_lock(&cpuprof_lock);
    if (!__atomic_load_n(&cpuprof_active, __ATOMIC_SEQ_CST)) {
        pthread_mutex_unlock(&cpuprof_lock);
        return;
    }
    pid_t tid = gettid();
    struct timespec cpu;
    clock_gettime(CLOCK_THREAD_CPUTIME_ID, &cpu);
    uint64_t now = (uint64_t)cpu.tv_sec * 1000000000ull + cpu.tv_nsec;
    for (int i = 0; i < cpuprof_ntimers; i++) {
        if (cpuprof_timers[i].tid == tid) {
            syscall(SYS_timer_delete, cpuprof_timers[i].timer);
            uint64_t rest = (now - cpuprof_timers[i].base_ns) % cpuprof_period_ns;
            cpuprof_timers[i] = cpuprof_timers[--cpuprof_ntimers];
            if (rest > 0 && fn != 0 && cpuprof_enter()) {
                cpuprof_add(&fn, 1, rest);
                cpuprof_leave();
            }
            break;
        }
    }
    pthread_mutex_unlock(&cpuprof_lock);
}

// Start sampling hz times per second of CPU time with room for the given
// number of distinct stacks. Returns 0 on failure.
int tinygo_cpuprof_start(int32_t hz, uint32_t stacks) {
    if (!cpuprof_reset(stacks)) {
        return 0;
    }
    cpuprof_period_ns = 1000000000 / hz;
    cpuprof_set_recording(1);

    struct sigaction act;
    memset(&act, 0, sizeof(act));
    act.sa_sigaction = cpuprof_handler;
    act.sa_flags = SA_RESTART | SA_SIGINFO;
    sigemptyset(&act.sa_mask);
    if (sigaction(SIGPROF, &act, &cpuprof_old_action) != 0) {
        cpuprof_set_recording(0);
        return 0;
    }

    cpuprof_begin();
    pthread_mutex_lock(&cpuprof_lock);
    __atomic_store_n(&cpuprof_active, 1, __ATOMIC_SEQ_CST);
    cpuprof_add_timers_locked();
    pthread_mutex_unlock(&cpuprof_lock);
    return 1;
}

void tinygo_cpuprof_stop(void) {
    pthread_mutex_lock(&cpuprof_lock);
    __atomic_store_n(&cpuprof_active, 0, __ATOMIC_SEQ_CST);
    for (int i = 0; i < cpuprof_ntimers; i++) {
        syscall(SYS_timer_delete, cpuprof_timers[i].timer);
    }
    cpuprof_ntimers = 0;
    pthread_mutex_unlock(&cpuprof_lock);
    cpuprof_end(0);
    // Wait for handlers that started before recording stopped.
    cpuprof_set_recording(0);
    struct sigaction act = cpuprof_old_action;
    if (!(act.sa_flags & SA_SIGINFO) && act.sa_handler == SIG_DFL) {
        // A SIGPROF that is still pending would otherwise end the process.
        act.sa_handler = SIG_IGN;
    }
    sigaction(SIGPROF, &act, NULL);
}

#else

// CPU profiling is only supported on amd64 and arm64. The task code calls
// these hooks on every architecture.
void tinygo_cpuprof_thread_start(void) {}
void tinygo_cpuprof_thread_exit(uintptr_t fn) {}

#endif
