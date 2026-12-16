//go:build gc.precise

package main

// The precise GC scans only the live part of paused stacks.
func checkDeadFrames(retained int) {
	if retained != 0 {
		println("retained", retained, "objects from dead frames")
		panic("dead stack frames were scanned")
	}
}
