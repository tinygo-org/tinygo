//go:build bcm2835

package bcm

const Device = "BCM2835"

// BCM2835 ARM Peripherals, section 1.2.3.
const PeripheralBase = 0x20000000

// The VideoCore sees ARM RAM through its L2 cache at 0x40000000.
// BCM2835 ARM Peripherals, section 1.2.4.
const busAlias = 0x40000000

const cacheLine = 32
