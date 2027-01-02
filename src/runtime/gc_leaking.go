//go:build gc.leaking

package runtime

// This GC implementation is the simplest useful memory allocator possible: it
// only allocates memory and never frees it. For some constrained systems, it
// may be the only memory allocator possible.

import (
	"internal/task"
	"sync/atomic"
	"unsafe"
)

const needsStaticHeap = true

var gcScanState atomic.Uint32

func scanCurrentStack() {}

// Ever-incrementing pointer: no memory is freed.
var heapptr uintptr

// leakingRegion is an extra heap region with its own bump pointer.
type leakingRegion struct {
	start uintptr
	ptr   uintptr
	end   uintptr
	caps  uint32
}

var leakingRegions [numHeapRegions - 1]leakingRegion

// Total amount allocated for runtime.MemStats
var gcTotalAlloc uint64

// Total number of calls to alloc()
var gcMallocs uint64

// Heap lock for parallel goroutines. No-op when single threaded.
var gcLock task.PMutex

// Total number of objected freed; for leaking collector this stays 0
const gcFrees = 0

// Inlining alloc() speeds things up slightly but bloats the executable by 50%,
// see https://github.com/tinygo-org/tinygo/issues/2674.  So don't.
//
//go:noinline
func alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer {
	return allocCaps(size, layout, 0)
}

// allocCaps is alloc for the heap regions that have the given caps. The
// compiler calls it for runtime/memory.New and runtime/memory.MakeSlice.
//
//go:noinline
func allocCaps(size uintptr, layout unsafe.Pointer, caps uint32) unsafe.Pointer {
	// TODO: this can be optimized by not casting between pointers and ints so
	// much. And by using platform-native data types (e.g. *uint8 for 8-bit
	// systems).
	gcLock.Lock()
	if caps != 0 && !leakingCapsAvailable(caps) {
		// Printing the message can allocate, so do not hold the lock.
		gcLock.Unlock()
		runtimeFatal("out of memory: no heap region with the requested caps")
	}
	size = align(size)
	gcTotalAlloc += uint64(size)
	gcMallocs++
	if numHeapRegions > 1 {
		// Use the primary region first, then the extra regions, and grow the
		// primary region last.
		primary := heapCapsMatch(heapCapGeneral|primaryHeapCaps, caps)
		addr := heapptr
		if !(primary && heapEnd-heapptr >= size) {
			addr = 0
			for i := range leakingRegions {
				r := &leakingRegions[i]
				if heapCapsMatch(r.caps, caps) && r.end-r.ptr >= size {
					addr = r.ptr
					r.ptr += size
					break
				}
			}
		} else {
			heapptr += size
		}
		if addr != 0 {
			gcLock.Unlock()
			pointer := unsafe.Pointer(addr)
			zero_new_alloc(pointer, size)
			return pointer
		}
		if !primary {
			gcLock.Unlock()
			runtimeFatal("out of memory")
		}
	}
	addr := heapptr
	heapptr += size
	if heapptr < addr {
		// The allocation size overflowed the heap pointer.
		gcLock.Unlock()
		runtimePanic(errOutOfMemory)
	}
	for heapptr > heapEnd {
		// Try to increase the heap and check again.
		// Use > instead of >= because an allocation that exactly
		// ends at heapEnd is still within heap boundaries.
		if growHeap() {
			continue
		}
		// Failed to make the heap bigger, so we must really be out of memory.
		// Printing the message can allocate, so do not hold the lock.
		gcLock.Unlock()
		runtimeFatal("out of memory")
	}
	gcLock.Unlock()

	pointer := unsafe.Pointer(addr)
	zero_new_alloc(pointer, size)
	return pointer
}

func free(ptr unsafe.Pointer) {
	// Memory is never freed.
}

//go:noinline
func freeTaskStack(ptr uintptr) {
}

func markRoots(start, end uintptr) {
	runtimeFatal("unreachable: markRoots")
}

// ReadMemStats populates m with memory statistics.
//
// The returned memory statistics are up to date as of the
// call to ReadMemStats. This would not do GC implicitly for you.
func ReadMemStats(m *MemStats) {
	gcLock.Lock()

	m.HeapIdle = 0
	m.HeapInuse = gcTotalAlloc
	m.HeapReleased = 0 // always 0, we don't currently release memory back to the OS.

	m.HeapSys = m.HeapInuse + m.HeapIdle
	m.GCSys = 0
	m.TotalAlloc = gcTotalAlloc
	m.Mallocs = gcMallocs
	m.Frees = gcFrees
	m.Sys = uint64(heapEnd - heapStart)
	for _, r := range leakingRegions {
		m.Sys += uint64(r.end - r.start)
	}
	// no free -- current in use heap is the total allocated
	m.HeapAlloc = gcTotalAlloc
	m.HeapObjects = gcMallocs
	m.Alloc = m.HeapAlloc
	m.NumGC = 0 // this GC never collects, so no cycle ever completes

	gcLock.Unlock()
}

func mallocs() uint64 {
	gcLock.Lock()
	mallocs := gcMallocs
	gcLock.Unlock()
	return mallocs
}

func GC() {
	// No-op.
}

func SetFinalizer(obj any, finalizer any) {
	// No-op.
}

func initHeap() {
	checkExtraHeapRegions()
	// Initialize this bump-pointer allocator to the start of the heap.
	// Needed here because heapStart may not be a compile-time constant.
	heapptr = heapStart
	specs := extraHeapRegions()
	for i, spec := range specs {
		start := align(spec.start)
		end := max(spec.end, start)
		leakingRegions[i] = leakingRegion{start: start, ptr: start, end: end, caps: spec.caps}
	}
}

// heapCapsOf returns the caps of the heap region that holds ptr, or 0 if ptr
// is not in a heap region.
func heapCapsOf(ptr uintptr) uint32 {
	for _, r := range leakingRegions {
		if ptr >= r.start && ptr < r.end {
			return r.caps
		}
	}
	if ptr >= heapStart && ptr < heapEnd {
		return heapCapGeneral | primaryHeapCaps
	}
	return 0
}

// leakingCapsAvailable reports whether any region may serve an allocation
// with the given caps. Caps 0 asks for ordinary memory.
func leakingCapsAvailable(caps uint32) bool {
	if heapCapsMatch(heapCapGeneral|primaryHeapCaps, caps) {
		return true
	}
	for i := range leakingRegions {
		if heapCapsMatch(leakingRegions[i].caps, caps) {
			return true
		}
	}
	return false
}

// setHeapEnd sets a new (larger) heapEnd pointer.
func setHeapEnd(newHeapEnd uintptr) {
	// This "heap" is so simple that simply assigning a new value is good
	// enough.
	heapEnd = newHeapEnd
}
