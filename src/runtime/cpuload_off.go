//go:build !(cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores))

package runtime

import "internal/task"

const (
	cpuLoadSched uint8 = iota
	cpuLoadIdle
	cpuLoadSpin
	cpuLoadGC
)

const cpuLoadEnabled = false

func cpuLoadSwitch(state uint8) (prev uint8) { return 0 }
func cpuLoadResume(t *task.Task)             {}
