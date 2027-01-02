//go:build !(linux && !baremetal && !tinygo.wasm)

package os

func Hostname() (name string, err error) {
	return "", ErrNotImplemented
}
