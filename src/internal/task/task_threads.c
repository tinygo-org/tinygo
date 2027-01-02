//go:build none

#define _GNU_SOURCE
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <unistd.h>

#ifdef __linux__
#include <semaphore.h>

// BDWGC also uses SIGRTMIN+6 on Linux, which seems like a reasonable choice.
#define taskPauseSignal (SIGRTMIN + 6)

#elif __APPLE__
#include <dispatch/dispatch.h>
// SIGIO is for interrupt-driven I/O.
// I don't think anybody should be using this nowadays, so I think we can
// repurpose it as a signal for GC.
// BDWGC uses a special way to pause/resume other threads on MacOS, which may be
// better but needs more work. Using signal keeps the code similar between Linux
// and MacOS.
#define taskPauseSignal SIGIO

#endif // __linux__, __APPLE__

// Pointer to the current task.Task structure.
// Ideally the entire task.Task structure would be a thread-local variable but
// this also works.
static __thread void *current_task;

struct state_pass {
    void      *(*start)(void*);
    void      *args;
    void      *task;
    uintptr_t *stackTop;
    pthread_t *thread;
    #if __APPLE__
    dispatch_semaphore_t startlock;
    #else
    sem_t     startlock;
    #endif
};

// Handle the GC pause in Go.
void tinygo_task_gc_pause(int sig);

// CPU profiler hooks, in src/runtime/cpuprof_darwin.c and cpuprof_linux.c.
void tinygo_cpuprof_thread_exit(uintptr_t fn);
#if __linux__
void tinygo_cpuprof_thread_start(void);
#endif

// Entry function of the goroutine running on this thread, or 0 on the main
// thread.
static __thread uintptr_t current_start;

// Called once before a thread exits, by returning from its goroutine or
// through tinygo_task_exit_thread.
static void thread_exiting(void) {
    tinygo_cpuprof_thread_exit(current_start);
}

// Initialize the main thread.
void tinygo_task_init(void *mainTask, pthread_t *thread, int *numCPU, void *context) {
    // Make sure the current task pointer is set correctly for the main
    // goroutine as well.
    current_task = mainTask;

    // Store the thread ID of the main thread.
    *thread = pthread_self();

    // Register the "GC pause" signal for the entire process.
    // Using pthread_kill, we can still send the signal to a specific thread.
    struct sigaction act = { 0 };
    act.sa_handler = tinygo_task_gc_pause;
    act.sa_flags = SA_RESTART;
    sigaction(taskPauseSignal, &act, NULL);

    #if __linux__
    tinygo_cpuprof_thread_start();
    #endif

    // Obtain the number of CPUs available on program start (for NumCPU).
    int num = sysconf(_SC_NPROCESSORS_ONLN);
    if (num <= 0) {
        // Fallback in case there is an error.
        num = 1;
    }
    *numCPU = num;
}

void tinygo_task_exited(void*);
void tinygo_task_started(void*);

// Helper to start a goroutine while also storing the 'task' structure.
static void* start_wrapper(void *arg) {
    struct state_pass *state = arg;
    void *(*start)(void*) = state->start;
    void *args = state->args;
    current_task = state->task;
    current_start = (uintptr_t)start;

    // Save the stack top for the GC. Use the frame address: args may lie above any
    // local and may be the only reference to the goroutine's closure.
    *(state->stackTop) = (uintptr_t)__builtin_frame_address(0);

    #if __linux__
    tinygo_cpuprof_thread_start();
    #endif

    // Set the thread ID here, as pthread_create may store it only after this
    // thread is on the active task list.
    *(state->thread) = pthread_self();

    #if __APPLE__
    // The signal was blocked by tinygo_task_start.
    sigset_t pause;
    sigemptyset(&pause);
    sigaddset(&pause, taskPauseSignal);
    pthread_sigmask(SIG_UNBLOCK, &pause, NULL);
    #endif

    // Join the active task list, so the GC can now stop and scan this thread.
    tinygo_task_started(current_task);

    // Notify the caller that the thread has successfully started and
    // initialized.
    #if __APPLE__
    dispatch_semaphore_signal(state->startlock);
    #else
    sem_post(&state->startlock);
    #endif

    // Run the goroutine function.
    start(args);

    thread_exiting();

    // Notify the Go side this thread will exit.
    tinygo_task_exited(current_task);

    return NULL;
};

// Start a new goroutine in an OS thread.
int tinygo_task_start(uintptr_t fn, void *args, void *task, pthread_t *thread, uintptr_t *stackTop, uintptr_t stackSize, void *context) {
    // Sanity check. Should get optimized away.
    if (sizeof(pthread_t) != sizeof(void*)) {
        __builtin_trap();
    }

    struct state_pass state = {
        .start     = (void*)fn,
        .args      = args,
        .task      = task,
        .stackTop  = stackTop,
        .thread    = thread,
    };
    #if __APPLE__
    state.startlock = dispatch_semaphore_create(0);
    #else
    sem_init(&state.startlock, 0, 0);
    #endif
    pthread_attr_t attrs;
    pthread_attr_init(&attrs);
	pthread_attr_setdetachstate(&attrs, PTHREAD_CREATE_DETACHED);
    pthread_attr_setstacksize(&attrs, stackSize);
    pthread_t created;
    #if __APPLE__
    // pthread_create and pthread_kill use the same lock. Do not stop for the GC
    // while holding it, because the GC needs it to stop the other threads.
    sigset_t pause, old;
    sigemptyset(&pause);
    sigaddset(&pause, taskPauseSignal);
    pthread_sigmask(SIG_BLOCK, &pause, &old);
    #endif
    int result = pthread_create(&created, &attrs, &start_wrapper, &state);
    #if __APPLE__
    pthread_sigmask(SIG_SETMASK, &old, NULL);
    #endif
    pthread_attr_destroy(&attrs);
	if (result != 0) {
		return result;
	}

    // Wait until the thread has been created and read all state_pass variables.
    #if __APPLE__
    dispatch_semaphore_wait(state.startlock, DISPATCH_TIME_FOREVER);
    dispatch_release(state.startlock);
    #else
    sem_wait(&state.startlock);
    sem_destroy(&state.startlock);
    #endif

    return result;
}

// Return the current task (for task.Current()).
void* tinygo_task_current(void) {
    return current_task;
}

// Exit the current thread.
void tinygo_task_exit_thread(void *context) {
    thread_exiting();
    pthread_exit(NULL);
}

// Send a signal to cause the task to pause for the GC mark phase.
void tinygo_task_send_gc_signal(pthread_t thread) {
    pthread_kill(thread, taskPauseSignal);
}
