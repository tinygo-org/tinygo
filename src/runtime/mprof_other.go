//go:build !((gc.conservative || gc.precise) && (((darwin || linux) && !baremetal) || (tinygo.wasm && tinygo.shadowstack)))

package runtime

// Memory profiling is not supported with this collector or target, so the
// profile is always empty.

const memProfileEnabled = false

//go:linkname pprof_enableMemProfile runtime/pprof.enableMemProfile
func pprof_enableMemProfile() {}

func memProfile(p []MemProfileRecord, inuseZero bool) (n int, ok bool) {
	return 0, true
}
