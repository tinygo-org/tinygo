//go:build 386 || amd64

package runtime

// TinyGo does not detect CPU features, so x/sys/cpu reports none, like internal/cpu.

//go:linkname sysCPUID vendor/golang.org/x/sys/cpu.cpuid
func sysCPUID(eaxArg, ecxArg uint32) (eax, ebx, ecx, edx uint32) {
	return 0, 0, 0, 0
}

//go:linkname sysXgetbv vendor/golang.org/x/sys/cpu.xgetbv
func sysXgetbv() (eax, edx uint32) {
	return 0, 0
}
