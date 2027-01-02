//go:build (!linux && !darwin) || baremetal || tinygo.wasi || wasm_unknown

package runtime

func startupRand() (uint64, bool) {
	return hardwareRand()
}
