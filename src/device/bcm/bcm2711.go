//go:build bcm2711

package bcm

const Device = "BCM2711"

// The firmware starts the ARM cores in low peripheral mode.
// BCM2711 ARM Peripherals, section 1.2.4.
const PeripheralBase = 0xfe000000

// ARM local peripherals in low peripheral mode.
// BCM2711 ARM Peripherals, section 6.5.2.
const LocalBase = 0xff800000

const busAlias = 0xc0000000

// CTR.DminLine of the Cortex-A72 is 4, which is 16 words.
const cacheLine = 64
