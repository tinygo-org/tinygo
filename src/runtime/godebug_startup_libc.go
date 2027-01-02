//go:build (linux && !baremetal && !tinygo.wasm) || darwin || windows

package runtime

func init() {
	if godebugEnvEnabled() {
		godebugStartup = startupEnv("GODEBUG")
	}
}
