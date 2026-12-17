//go:build scheduler.threads || scheduler.cores

package sync_test

import (
	"sync"
	"testing"
)

func TestPoolLocalAfterShards(t *testing.T) {
	p := sync.Pool{New: func() any { return &testItem{} }}
	p.Put(&testItem{val: 7})
	sync.PoolUseShards(&p)
	if x := p.Get().(*testItem); x.val != 7 {
		t.Errorf("item put before the switch to shards: got %v, want 7", x.val)
	}
	p.Put(&testItem{val: 8})
	if x := p.Get().(*testItem); x.val != 8 {
		t.Errorf("item put after the switch to shards: got %v, want 8", x.val)
	}
}
