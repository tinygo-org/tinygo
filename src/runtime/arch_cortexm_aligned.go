//go:build cortexm && !(cortexm3 || cortexm4 || cortexm7 || cortexm33)

package runtime

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
const hasFastUnaligned = false
