//go:build tinygo.unwind.explicit && scheduler.cores

package runtime

var unwindPendingSignal [numCPU]bool

//go:inline
func getUnwindSignal() bool {
	return unwindPendingSignal[currentCPU()]
}

//go:inline
//go:noheap
func setUnwindSignal(unwinding bool) {
	unwindPendingSignal[currentCPU()] = unwinding
}
