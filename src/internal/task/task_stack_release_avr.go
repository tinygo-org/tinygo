//go:build (scheduler.tasks || scheduler.cores) && avr

package task

// AVR has only a few kilobytes of heap, so an exited goroutine's stack is
// released right away instead of waiting for the GC to find it unreachable.
const hasReleasableStack = true
