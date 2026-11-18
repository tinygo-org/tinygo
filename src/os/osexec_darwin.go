//go:build darwin

package os

import "unsafe"

// spawnFileActions has the layout of posix_spawn_file_actions_t in the macOS SDK, which is void *.
type spawnFileActions struct {
	actions unsafe.Pointer
}

// spawnAttr has the layout of posix_spawnattr_t in the macOS SDK, which is void *.
type spawnAttr struct {
	attr unsafe.Pointer
}

// init sets POSIX_SPAWN_CLOEXEC_DEFAULT, so the child inherits only the fds that have a file action.
// See posix_spawnattr_setflags(3) and sys/spawn.h in the macOS SDK.
func (sa *spawnAttr) init() int32 {
	if errno := libc_posix_spawnattr_init(sa); errno != 0 {
		return errno
	}
	const _POSIX_SPAWN_CLOEXEC_DEFAULT = 0x4000
	if errno := libc_posix_spawnattr_setflags(sa, _POSIX_SPAWN_CLOEXEC_DEFAULT); errno != 0 {
		libc_posix_spawnattr_destroy(sa)
		return errno
	}
	return 0
}

func (sa *spawnAttr) destroy() {
	libc_posix_spawnattr_destroy(sa)
}

func (sa *spawnAttr) ptr() unsafe.Pointer {
	return unsafe.Pointer(sa)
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

//export posix_spawnattr_init
func libc_posix_spawnattr_init(sa *spawnAttr) int32

//export posix_spawnattr_setflags
func libc_posix_spawnattr_setflags(sa *spawnAttr, flags int16) int32

//export posix_spawnattr_destroy
func libc_posix_spawnattr_destroy(sa *spawnAttr) int32
