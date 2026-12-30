//go:build cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores)

package task

// Workload is the CPU load accounting group of a task.
type Workload struct {
	ID uint8
}

// inheritWorkload puts a new task in the group of the task that starts it.
func inheritWorkload(t *Task) {
	if parent := Current(); parent != nil {
		t.Workload = parent.Workload
	}
}
