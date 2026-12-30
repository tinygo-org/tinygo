//go:build xtensa && !(cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores))

package interrupt

func cpuLoadEnterISR() (prev uint8)          { return 0 }
func cpuLoadSwitch(state uint8) (prev uint8) { return 0 }
