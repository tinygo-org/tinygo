//go:build bcm2837

package bcm

const Device = "BCM2837"

// Same peripheral base and bus alias as the BCM2836.
// https://www.raspberrypi.com/documentation/computers/processors.html#bcm2837
const PeripheralBase = 0x3f000000

// Quad-A7 control rev 3.4, chapter 4.
const LocalBase = 0x40000000

const busAlias = 0xc0000000

// Cortex-A53 MPCore TRM r0p4, section 6.1.
const cacheLine = 64
