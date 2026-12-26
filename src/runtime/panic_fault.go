//go:build (darwin || (linux && !baremetal && !nintendoswitch) || windows) && !tinygo.wasm

package runtime

// faultsPanic is set where a memory fault becomes a panic.
const faultsPanic = true
