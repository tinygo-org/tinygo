//go:build !baremetal && !tinygo.wasm && !nintendoswitch

package os

import (
	"syscall"
	"unsafe"
)

// spawnFileActions has the layout of posix_spawn_file_actions_t in musl and glibc.
type spawnFileActions struct {
	_       [2]int32
	actions unsafe.Pointer
	_       [16]int32
}

// spawnAttr has the size of posix_spawnattr_t in musl and glibc, which is 336 bytes.
type spawnAttr struct {
	_ [42]uint64
}

const spawnDefaultFlags = 0

// spawnSupportsSys reports whether sys sets no field other than Setpgid and Pgid.
func spawnSupportsSys(sys *syscall.SysProcAttr) bool {
	return sys.Chroot == "" && sys.Credential == nil && !sys.Ptrace && !sys.Setsid &&
		!sys.Setctty && !sys.Noctty && sys.Ctty == 0 && !sys.Foreground &&
		sys.Pdeathsig == 0 && sys.Cloneflags == 0 && sys.Unshareflags == 0 &&
		sys.UidMappings == nil && sys.GidMappings == nil && !sys.GidMappingsEnableSetgroups &&
		sys.AmbientCaps == nil && !sys.UseCgroupFD && sys.CgroupFD == 0 && sys.PidFD == nil &&
		spawnSupportsSysGo128(sys)
}

// spawnKeepFd keeps fd open in the child. adddup2 with the same fd clears FD_CLOEXEC, see
// https://pubs.opengroup.org/onlinepubs/9799919799/functions/posix_spawn_file_actions_adddup2.html
func spawnKeepFd(fa *spawnFileActions, fd int32) int32 {
	return libc_posix_spawn_file_actions_adddup2(fa, fd, fd)
}

func spawnClose(fa *spawnFileActions, fd int32) int32 {
	return libc_posix_spawn_file_actions_addclose(fa, fd)
}
