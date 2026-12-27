//go:build !(cortexm0 || cortexm0plus)

package runtime

// memcmpNoShift disables the shift-combine path of memcmp.
const memcmpNoShift = false
