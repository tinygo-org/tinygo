//go:build scheduler.cores

package sync

import _ "unsafe"

//go:linkname numCPU runtime.NumCPU
func numCPU() int

//go:linkname runtime_currentCPU runtime.currentCPU
func runtime_currentCPU() uint32

// shardIndex picks the shard from the core the goroutine runs on.
func shardIndex(n int) int {
	return int(runtime_currentCPU() % uint32(n))
}
