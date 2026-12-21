//go:build scheduler.threads

package sync

import "internal/task"

func numCPU() int {
	return task.NumCPU()
}

// shardIndex picks the shard from the goroutine ID, so a goroutine keeps its shard.
func shardIndex(n int) int {
	return int(task.Current().ID() % uintptr(n))
}
