//go:build gc.precise

package main

// The precise GC scans only the live part of paused stacks. Allow a few words
// that the frames of park may still reach. A whole stack scan retains them all.
func checkDeadFrames(retained, tasks int) {
	if retained > tasks*deadObjs/4 {
		println("retained", retained, "objects from dead frames")
		panic("dead stack frames were scanned")
	}
}
