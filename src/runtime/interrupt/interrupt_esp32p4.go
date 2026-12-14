//go:build esp32p4

package interrupt

const numCores = 2

// numCPUInterrupts keeps the earlier P4 limit of CPU interrupts 1 through 47.
const numCPUInterrupts = 48

// clicAttr sets rising edge trigger.
const clicAttr = 0xC2
