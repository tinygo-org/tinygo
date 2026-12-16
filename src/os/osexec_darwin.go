//go:build darwin

package os

import (
	"syscall"
	"unsafe"
)

// spawnFileActions has the layout of posix_spawn_file_actions_t in the macOS SDK, which is void *.
type spawnFileActions struct {
	actions unsafe.Pointer
}

// spawnAttr has the layout of posix_spawnattr_t in the macOS SDK, which is void *.
type spawnAttr struct {
	attr unsafe.Pointer
}

// POSIX_SPAWN_CLOEXEC_DEFAULT makes the child inherit only the fds that have a file action.
// See posix_spawnattr_setflags(3) and sys/spawn.h in the macOS SDK.
const spawnDefaultFlags = 0x4000

// spawnSupportsSys reports whether sys sets no field other than Setpgid and Pgid.
func spawnSupportsSys(sys *syscall.SysProcAttr) bool {
	return *sys == syscall.SysProcAttr{Setpgid: sys.Setpgid, Pgid: sys.Pgid}
}

// spawnKeepFd keeps fd open in the child. On macOS adddup2 with the same fd keeps FD_CLOEXEC,
// so use addinherit_np, see posix_spawn_file_actions_addclose(3).
func spawnKeepFd(fa *spawnFileActions, fd int32) int32 {
	return libc_posix_spawn_file_actions_addinherit_np(fa, fd)
}

// spawnClose adds no action, because POSIX_SPAWN_CLOEXEC_DEFAULT closes fd in the child.
// A close action fails posix_spawn with EBADF if fd is not open in the parent.
func spawnClose(fa *spawnFileActions, fd int32) int32 {
	return 0
}

//export posix_spawn_file_actions_addinherit_np
func libc_posix_spawn_file_actions_addinherit_np(fa *spawnFileActions, fd int32) int32
