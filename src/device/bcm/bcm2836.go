//go:build bcm2836

package bcm

const Device = "BCM2836"

// The BCM2835 peripherals moved to 0x3f000000.
// https://www.raspberrypi.com/documentation/computers/processors.html#bcm2836
const PeripheralBase = 0x3f000000

// Quad-A7 control rev 3.4, chapter 4.
const LocalBase = 0x40000000

// The VideoCore sees ARM RAM uncached at 0xc0000000.
// U-Boot arch/arm/mach-bcm283x/phys2bus.c.
const busAlias = 0xc0000000

// Cortex-A7 MPCore TRM r0p5, section 6.1.
const cacheLine = 64
