//go:build esp32

package watchdog

// MWDT1 runs from the APB clock and has no config update bit.
const wdtConfUpdate = 0

const wdtClockMHz = 80

func wdtClockInit() {}
