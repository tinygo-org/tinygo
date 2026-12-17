//go:build !scheduler.threads && !scheduler.cores

package sync

const poolFirstCap = 0

// Pool is a very simple implementation of sync.Pool.
type Pool struct {
	New   func() any
	local poolLocal
}

// Get returns an item in the pool, or the value of calling Pool.New() if there are no items.
func (p *Pool) Get() any {
	p.local.lock.Lock()
	x, ok := p.local.get()
	p.local.lock.Unlock()
	if ok {
		return x
	}
	if p.New == nil {
		return nil
	}
	return p.New()
}

// Put adds a value back into the pool.
func (p *Pool) Put(x any) {
	if x == nil {
		return
	}
	p.local.put(x)
}
