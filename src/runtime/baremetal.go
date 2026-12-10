//go:build baremetal

package runtime

const baremetal = true

//go:linkname syscall_Exit syscall.Exit
func syscall_Exit(code int) {
	exit(code)
}
