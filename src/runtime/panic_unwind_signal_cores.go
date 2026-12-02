//go:build tinygo.unwind.explicit && scheduler.cores

package runtime

var unwindPendingSignal [numCPU]bool

func getUnwindSignal() bool {
	return unwindPendingSignal[currentCPU()]
}

//go:noheap
func setUnwindSignal(unwinding bool) {
	unwindPendingSignal[currentCPU()] = unwinding
}
