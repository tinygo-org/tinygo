//go:build py32 && ((py32_no_hsi_fs && !py32e407xx) || py32f032xx)

package machine

const defaultCPUFrequencyHz = 8_000_000
