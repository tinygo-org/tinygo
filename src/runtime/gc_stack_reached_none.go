//go:build !(scheduler.asyncify || scheduler.tasks || scheduler.cores)

package runtime

func stackReached(header uintptr) {}
