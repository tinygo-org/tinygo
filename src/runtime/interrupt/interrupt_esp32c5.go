//go:build esp32c5

package interrupt

const numCores = 1

// numCPUInterrupts is SOC_CPU_INTR_NUM in ESP-IDF soc/esp32c5/include/soc/soc_caps.h.
const numCPUInterrupts = 32

// clicAttr sets level trigger. The peripheral interrupts are level signals.
// See ESP-IDF soc/esp32c5/include/soc/interrupts.h.
const clicAttr = 0xC0
