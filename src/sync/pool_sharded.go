//go:build scheduler.threads || scheduler.cores

package sync

import (
	"sync/atomic"
	"unsafe"
)

// Pool is a simple implementation of sync.Pool. It uses one list until two
// goroutines use it at the same time, and then one shard per CPU. It does not
// go back to one list.
type Pool struct {
	New    func() interface{}
	local  poolLocal
	shards atomic.Pointer[[]poolShard]
}

// One cache line, so the item arrays of different shards are not next to
// each other on the heap.
const poolFirstCap = 128 / unsafe.Sizeof(interface{}(nil))

// Padded to 128 bytes, the cache line size on Apple M-series CPUs.
type poolShard struct {
	poolLocal
	_ [128 - unsafe.Sizeof(poolLocal{})%128]byte
}

// Get returns an item in the pool, or the value of calling Pool.New() if there are no items.
func (p *Pool) Get() interface{} {
	var all []poolShard
	if sp := p.shards.Load(); sp != nil {
		all = *sp
	} else if p.local.lock.TryLock() {
		x, ok := p.local.get()
		p.local.lock.Unlock()
		if ok {
			return x
		}
		return p.new()
	} else {
		all = p.allocShards()
	}
	i := shardIndex(len(all))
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
	// Items put before the switch to shards stay in p.local.
	if !ok && p.local.lock.TryLock() {
		x, ok = p.local.get()
		p.local.lock.Unlock()
	}
	if ok {
		return x
	}
	return p.new()
}

// Put adds a value back into the pool.
func (p *Pool) Put(x interface{}) {
	if x == nil {
		return
	}
	var all []poolShard
	if sp := p.shards.Load(); sp != nil {
		all = *sp
	} else if p.local.lock.TryLock() {
		p.local.push(x)
		p.local.lock.Unlock()
		return
	} else {
		all = p.allocShards()
	}
	all[shardIndex(len(all))].put(x)
}

func (p *Pool) allocShards() []poolShard {
	shards := make([]poolShard, max(numCPU(), 1))
	if !p.shards.CompareAndSwap(nil, &shards) {
		return *p.shards.Load()
	}
	return shards
}

func (p *Pool) new() interface{} {
	if p.New == nil {
		return nil
	}
	return p.New()
}
