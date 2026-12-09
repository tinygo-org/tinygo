//go:build (darwin || linux) && scheduler.threads && (amd64 || arm64)

// Profiling needs the threads scheduler. With the other schedulers goroutines
// run on heap stacks that the frame walker cannot bound.

package runtime

import "unsafe"

// Number of distinct stacks the CPU profiler can hold. Samples with the same
// stack are merged, so this does not limit how long a profile can run.
const cpuProfileStacks = 1 << 13

// Layout of an entry in the stack table, see src/runtime/cpuprof.c.
const (
	cpuProfileState      = 0
	cpuProfileN          = 2
	cpuProfileCount      = 3
	cpuProfileNs         = 4
	cpuProfilePCs        = 5
	cpuProfileFull       = 2
	cpuProfileMaxPCs     = 64
	cpuProfileEntryWords = cpuProfilePCs + cpuProfileMaxPCs
)

//export tinygo_cpuprof_start
func tinygo_cpuprof_start(hz int32, stacks uint32) int32

//export tinygo_cpuprof_stop
func tinygo_cpuprof_stop()

//export tinygo_cpuprof_stacks
//go:noescape
func tinygo_cpuprof_stacks(entries, entryWords *uint32) unsafe.Pointer

//export tinygo_cpuprof_unsampled
func tinygo_cpuprof_unsampled(unattributed, sampler *uint64, dropped *uint32, droppedNs *uint64)

// The same default sampling rate as Go.
const cpuProfileDefaultHz = 100

// pprof_cpuProfileStart starts profiling at the rate from SetCPUProfileRate,
// or at the default rate. It returns the rate, or 0 on failure.
//
//go:linkname pprof_cpuProfileStart runtime/pprof.cpuProfileStart
func pprof_cpuProfileStart() int32 {
	old := cpuProfileRate.Load()
	hz := old
	if hz == 0 {
		hz = cpuProfileDefaultHz
	}
	if old&cpuProfileOn != 0 || !cpuProfileRate.CompareAndSwap(old, hz|cpuProfileOn) {
		return 0
	}
	if tinygo_cpuprof_start(int32(hz), cpuProfileStacks) == 0 {
		cpuProfileRate.Store(0)
		return 0
	}
	return int32(hz)
}

// pprof_cpuProfileStop stops profiling and returns the samples, each as the
// number of PCs, the count, the CPU time in nanoseconds and the PCs, leaf first.
//
//go:linkname pprof_cpuProfileStop runtime/pprof.cpuProfileStop
func pprof_cpuProfileStop() []uintptr {
	tinygo_cpuprof_stop()
	cpuProfileRate.Store(0)
	samples := appendUnsampled(nil)
	var entries, entryWords uint32
	buf := tinygo_cpuprof_stacks(&entries, &entryWords)
	if buf == nil || entryWords != cpuProfileEntryWords {
		return samples
	}
	table := unsafe.Slice((*uintptr)(buf), uintptr(entries)*uintptr(entryWords))
	for i := uintptr(0); i < uintptr(entries); i++ {
		e := table[i*uintptr(entryWords) : (i+1)*uintptr(entryWords)]
		n := e[cpuProfileN]
		if e[cpuProfileState] != cpuProfileFull || e[cpuProfileCount] == 0 || n == 0 || n > cpuProfileMaxPCs {
			continue
		}
		samples = append(samples, n, e[cpuProfileCount], e[cpuProfileNs])
		samples = append(samples, e[cpuProfilePCs:cpuProfilePCs+n]...)
	}
	return samples
}

// Fake PCs for CPU time no sample covers. runtime/pprof gives them names.
const (
	cpuProfileUnattributedPC = 1
	cpuProfileProfilerPC     = 2
	cpuProfileDroppedPC      = 3
)

// appendUnsampled adds samples for CPU time used while profiling that the
// sampler did not attribute to a stack.
func appendUnsampled(samples []uintptr) []uintptr {
	var unattributed, sampler, droppedNs uint64
	var dropped uint32
	tinygo_cpuprof_unsampled(&unattributed, &sampler, &dropped, &droppedNs)
	if unattributed > 0 {
		samples = append(samples, 1, 1, uintptr(unattributed), cpuProfileUnattributedPC)
	}
	if sampler > 0 {
		samples = append(samples, 1, 1, uintptr(sampler), cpuProfileProfilerPC)
	}
	if dropped > 0 {
		samples = append(samples, 1, uintptr(dropped), uintptr(droppedNs), cpuProfileDroppedPC)
	}
	return samples
}
