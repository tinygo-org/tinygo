package machine

import (
	"runtime"
	"sync"
	"testing"
)

// TestRingBufferConcurrent runs Put and Get on separate threads while the buffer is mostly full.
// The test is amd64 only, because volatile accesses do not order memory between arm64 cores.
func TestRingBufferConcurrent(t *testing.T) {
	const total = 1 << 20
	var rb RingBuffer
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < total; {
			if rb.Put(byte(i)) {
				i++
			} else {
				runtime.Gosched()
			}
		}
	}()
	bad := 0
	for i := 0; i < total; {
		b, ok := rb.Get()
		if !ok {
			runtime.Gosched()
			continue
		}
		if b != byte(i) {
			bad++
		}
		i++
	}
	wg.Wait()
	if bad != 0 {
		t.Errorf("Get returned the wrong byte %d times in %d", bad, total)
	}
}
