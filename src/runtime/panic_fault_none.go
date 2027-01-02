//go:build !((darwin || (linux && !baremetal && !nintendoswitch) || windows) && !tinygo.wasm)

package runtime

const faultsPanic = false
