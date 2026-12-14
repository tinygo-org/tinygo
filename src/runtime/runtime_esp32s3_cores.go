//go:build esp32s3 && scheduler.cores

package runtime

import (
	"device/esp"
)

func initCore1() {
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_FROM_CPU_INTR0].Set(crossCoreCPUInterrupt)
	esp.INTERRUPT_CORE1.CORE_1_INTR_MAP[esp.IRQ_FROM_CPU_INTR1].Set(crossCoreCPUInterrupt)
}

func resetCore1() {
	esp.SYSTEM.SetCORE_1_CONTROL_0_CONTROL_CORE_1_CLKGATE_EN(1)
	esp.SYSTEM.SetCORE_1_CONTROL_0_CONTROL_CORE_1_RUNSTALL(0)
	esp.SYSTEM.SetCORE_1_CONTROL_0_CONTROL_CORE_1_RESETING(1)
	esp.SYSTEM.SetCORE_1_CONTROL_0_CONTROL_CORE_1_RESETING(0)
}

// waitForInterrupt returns at once. A sleep on this scheduler ends with a flag and no
// interrupt, and the TIMG0 alarm goes to core 0 only.
func waitForInterrupt(core uint32) {}
