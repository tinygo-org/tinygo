//go:build !baremetal && (gc.boehm || gc.conservative || gc.precise)

package runtime_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var staleSink atomic.Uint32

//go:noinline
func deepAlloc(depth, size int) {
	buf := make([]byte, size)
	buf[0] = byte(depth)
	if depth > 0 {
		deepAlloc(depth-1, size)
	}
	staleSink.Add(uint32(buf[0]))
}

// Deep calls leave pointers to large buffers in the unused part of a goroutine
// stack. The GC must not treat those stale words as roots.
func TestGCStackStale(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("boehm scans whole goroutine stacks with the tasks scheduler")
	}
	t.Run("Channel", func(t *testing.T) {
		release := make(chan struct{})
		testStaleStacks(t, func() { <-release }, func() { close(release) })
	})
	t.Run("Sleep", func(t *testing.T) {
		testStaleStacks(t, func() { time.Sleep(300 * time.Millisecond) }, func() {})
	})
}

func testStaleStacks(t *testing.T, park, release func()) {
	// wasmtime allows 64 live wasip3 goroutines by default.
	const goroutines, depth, size = 48, 20, 16 << 10
	before := heapInuse()
	var parked, done sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		parked.Add(1)
		done.Go(func() {
			deepAlloc(depth, size)
			held := newObject(i)
			parked.Done()
			park()
			held.check("parked goroutine")
		})
	}
	parked.Wait()
	after := heapInuse()
	release()
	done.Wait()

	// Retaining every buffer would take this many bytes.
	garbage := uint64(goroutines * (depth + 1) * size)
	if after > before+garbage/4 {
		t.Errorf("stale stack words kept garbage alive: heap grew from %d to %d bytes", before, after)
	}
}
