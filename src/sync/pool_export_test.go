//go:build scheduler.threads || scheduler.cores

package sync

// PoolUseShards switches p to shards, as if two goroutines had used it at once.
func PoolUseShards(p *Pool) {
	p.allocShards()
}
