//go:build cortexm0 || cortexm0plus

package runtime

// memcmpNoShift disables the shift-combine path of memcmp.
// This requires more registers than some hardware has.
const memcmpNoShift = true
