//go:build scheduler.threads

package sync

import (
	"internal/task"
	"sync/atomic"
	"unsafe"
)

// Pool is a simple implementation of sync.Pool with one shard per CPU, so
// goroutines on different threads do not all wait on one lock.
type Pool struct {
	New    func() interface{}
	shards atomic.Pointer[[]poolShard]
}

// Padded to 128 bytes, the cache line size on Apple M-series CPUs.
type poolShard struct {
	poolLocal
	_ [128 - unsafe.Sizeof(poolLocal{})%128]byte
}

func (p *Pool) shard() (int, []poolShard) {
	s := p.shards.Load()
	if s == nil {
		n := task.NumCPU()
		if n < 1 {
			n = 1
		}
		shards := make([]poolShard, n)
		if p.shards.CompareAndSwap(nil, &shards) {
			s = &shards
		} else {
			s = p.shards.Load()
		}
	}
	all := *s
	return int(task.Current().ID() % uintptr(len(all))), all
}

// Get returns an item in the pool, or the value of calling Pool.New() if there are no items.
func (p *Pool) Get() interface{} {
	i, all := p.shard()
	own := &all[i]
	own.lock.Lock()
	x, ok := own.get()
	own.lock.Unlock()
	// Start after the own shard, like Go, so goroutines do not all try shard 0 first.
	// With many CPUs, an atomic item count per shard could skip empty shards without TryLock.
	for j := 1; !ok && j < len(all); j++ {
		s := &all[(i+j)%len(all)]
		if !s.lock.TryLock() {
			continue
		}
		x, ok = s.get()
		s.lock.Unlock()
	}
	if ok {
		return x
	}
	if p.New == nil {
		return nil
	}
	return p.New()
}

// Put adds a value back into the pool.
func (p *Pool) Put(x interface{}) {
	if x == nil {
		return
	}
	i, all := p.shard()
	all[i].put(x)
}
