//go:build (scheduler.tasks || scheduler.cores) && !avr

package task

// Other targets leave exited goroutine stacks to the GC.
const hasReleasableStack = false
