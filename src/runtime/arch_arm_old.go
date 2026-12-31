//go:build ((arm && !baremetal && !tinygo.wasm) || (arm && arm7tdmi) || (arm && (bcm2711 || bcm2835 || bcm2836 || bcm2837 || am335x))) && !arm.7

package runtime

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
// This requires ARMv6 or newer, but LLVM wants ARMv7 instead?
const hasFastUnaligned = false
