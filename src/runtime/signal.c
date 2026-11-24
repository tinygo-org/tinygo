//go:build none

// Ignore the //go:build above. This file is manually included on Linux and
// MacOS to provide os/signal support.

#include <stdint.h>
#include <signal.h>
#include <time.h>
#include <unistd.h>

// Signal handler in the runtime.
void tinygo_signal_handler(int sig);

// sigpipe_wanted is set while the program has asked for SIGPIPE through
// os/signal, by Notify or Ignore.
static volatile sig_atomic_t sigpipe_wanted;

// SIGPIPE has a handler that does nothing, not SIG_IGN, so that children
// get the default action across exec, as in Go.
static void sigpipe_noop(int sig) {}

void tinygo_sigpipe_init(void) {
    struct sigaction act = { 0 };
    act.sa_handler = &sigpipe_noop;
    act.sa_flags = SA_RESTART;
    sigaction(SIGPIPE, &act, NULL);
}

static int signal_owned_by_runtime(uint32_t sig) {
    struct sigaction cur = { 0 };
    if (sigaction(sig, NULL, &cur) != 0) {
        return 1;
    }
    return cur.sa_handler != SIG_DFL &&
           cur.sa_handler != SIG_IGN &&
           cur.sa_handler != &tinygo_signal_handler &&
           cur.sa_handler != &sigpipe_noop;
}

// Enable a signal from the runtime.
void tinygo_signal_enable(uint32_t sig) {
    if (sig == SIGPIPE) sigpipe_wanted = 1;
    if (signal_owned_by_runtime(sig)) {
        return;
    }
    struct sigaction act = { 0 };
    act.sa_handler = &tinygo_signal_handler;
    act.sa_flags = SA_RESTART;
    sigaction(sig, &act, NULL);
}

void tinygo_signal_ignore(uint32_t sig) {
    if (sig == SIGPIPE) sigpipe_wanted = 1;
    if (signal_owned_by_runtime(sig)) {
        return;
    }
    struct sigaction act = { 0 };
    act.sa_handler = SIG_IGN;
    sigaction(sig, &act, NULL);
}

void tinygo_signal_disable(uint32_t sig) {
    if (sig == SIGPIPE) sigpipe_wanted = 0;
    if (signal_owned_by_runtime(sig)) {
        return;
    }
    if (sig == SIGPIPE) {
        tinygo_sigpipe_init();
        return;
    }
    struct sigaction act = { 0 };
    act.sa_handler = SIG_DFL;
    sigaction(sig, &act, NULL);
}

int tinygo_signal_ignored(uint32_t sig) {
    struct sigaction act = { 0 };
    if (sigaction(sig, NULL, &act) != 0) {
        return 0;
    }
    return act.sa_handler == SIG_IGN;
}

// Die by SIGPIPE after a failed write to stdout or stderr, as Go does, unless
// the program asked for the signal.
void tinygo_sigpipe(void) {
    if (sigpipe_wanted) return;
    struct sigaction act = { 0 };
    act.sa_handler = SIG_DFL;
    sigaction(SIGPIPE, &act, NULL);
    sigset_t set;
    sigemptyset(&set);
    sigaddset(&set, SIGPIPE);
    pthread_sigmask(SIG_UNBLOCK, &set, NULL);
    raise(SIGPIPE);
    // As in Go's dieFromSignal, exit if the signal did not end the process.
    _exit(2);
}
