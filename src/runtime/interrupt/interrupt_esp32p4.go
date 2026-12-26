//go:build esp32p4

package interrupt

const numCores = 2

// numCPUInterrupts is SOC_CPU_INTR_NUM in ESP-IDF soc/esp32p4/include/soc/soc_caps.h.
const numCPUInterrupts = 32

// clicAttr sets rising edge trigger.
const clicAttr = 0xC2
