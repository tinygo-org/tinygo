//go:build !(cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores))

package task

// Workload is only used by CPU load accounting.
type Workload struct{}

func inheritWorkload(t *Task) {}
