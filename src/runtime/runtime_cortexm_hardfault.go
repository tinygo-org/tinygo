//go:build atsamd21 || nrf51 || py32 || (armv6m && platformhooks)

package runtime

// This function is called at HardFault with the registers that the CPU pushed. The handler runs
// on MSP, but a goroutine runs on PSP. HardFault_Handler in src/device/arm/cortexm.S selects one.
//
// For details, see:
// https://community.arm.com/developer/ip-products/system/f/embedded-forum/3257/debugging-a-cortex-m0-hard-fault
// https://blog.feabhas.com/2013/02/developing-a-generic-hard-fault-handler-for-arm-cortex-m3cortex-m4/
//
//export handleHardFault
func handleHardFault(sp *interruptStack) {
	print("panic: runtime error at ", sp.PC, ": HardFault with sp=", sp, " lr=", sp.LR)
	// TODO: try to find the cause of the hard fault. Especially on Cortex-M3
	// and higher it is possible to find more detailed information in special
	// status registers.
	println()
	abort()
}
