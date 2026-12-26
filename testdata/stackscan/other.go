//go:build !gc.precise

package main

// Other GCs may scan whole stacks.
func checkDeadFrames(retained, tasks int) {}
