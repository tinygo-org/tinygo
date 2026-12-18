//go:build scheduler.asyncify || scheduler.tasks || scheduler.cores

package runtime

import "internal/task"

// stackReached is called with the address of the header of a goroutine stack.
func stackReached(header uintptr) { task.StackReached(header) }
