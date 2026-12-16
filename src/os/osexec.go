//go:build (linux || darwin) && !baremetal && !tinygo.wasm && !nintendoswitch

package os

import (
	"internal/syscall/unix"
	"runtime"
	"syscall"
)

// spawn starts path with argv and the attributes in attr and returns the pid of the new process.
// attr.Files[i] becomes file descriptor i in the new process, and a nil entry closes it.
func spawn(path string, argv []string, attr *ProcAttr) (int, error) {
	var fa spawnFileActions
	if errno := libc_posix_spawn_file_actions_init(&fa); errno != 0 {
		return 0, syscall.Errno(errno)
	}
	defer libc_posix_spawn_file_actions_destroy(&fa)

	var sa spawnAttr
	if errno := sa.init(attr.Sys); errno != 0 {
		return 0, syscall.Errno(errno)
	}
	defer libc_posix_spawnattr_destroy(&sa)

	if attr.Dir != "" {
		dirp := cstring(attr.Dir)
		if errno := libc_posix_spawn_file_actions_addchdir_np(&fa, &dirp[0]); errno != 0 {
			return 0, syscall.Errno(errno)
		}
	}

	files := attr.Files
	for i, f := range files {
		var errno int32
		if f == nil {
			errno = spawnClose(&fa, int32(i))
		} else {
			fd := int(f.Fd())
			if fd == i {
				errno = spawnKeepFd(&fa, int32(fd))
			} else {
				if fd < len(files) {
					// An earlier action could replace fd, so pass a copy above the slots.
					nfd, err := dupCloexec(fd, len(files))
					if err != nil {
						return 0, err
					}
					defer syscall.Close(nfd)
					fd = nfd
				}
				errno = libc_posix_spawn_file_actions_adddup2(&fa, int32(fd), int32(i))
			}
		}
		if errno != 0 {
			return 0, syscall.Errno(errno)
		}
	}

	pathp := cstring(path)
	argvp := cstrings(argv)
	envp := cstrings(attr.Env)
	var pid int32
	syscall.ForkLock.Lock()
	errno := libc_posix_spawn(&pid, &pathp[0], &fa, &sa, &argvp[0], &envp[0])
	syscall.ForkLock.Unlock()
	runtime.KeepAlive(files)
	if errno != 0 {
		return 0, syscall.Errno(errno)
	}
	return int(pid), nil
}

// init sets the default flags and the process group that sys asks for.
func (sa *spawnAttr) init(sys *syscall.SysProcAttr) int32 {
	if errno := libc_posix_spawnattr_init(sa); errno != 0 {
		return errno
	}
	flags := int16(spawnDefaultFlags)
	var errno int32
	if sys != nil && sys.Setpgid {
		// POSIX_SPAWN_SETPGROUP is 2 in spawn.h of musl, glibc and the macOS SDK.
		const _POSIX_SPAWN_SETPGROUP = 2
		flags |= _POSIX_SPAWN_SETPGROUP
		errno = libc_posix_spawnattr_setpgroup(sa, int32(sys.Pgid))
	}
	if errno == 0 {
		errno = libc_posix_spawnattr_setflags(sa, flags)
	}
	if errno != 0 {
		libc_posix_spawnattr_destroy(sa)
	}
	return errno
}

// dupCloexec returns a close-on-exec copy of fd at the lowest free fd that is not below min.
func dupCloexec(fd, min int) (int, error) {
	return unix.Fcntl(fd, syscall.F_DUPFD_CLOEXEC, min)
}

func cstring(s string) []byte {
	data := make([]byte, len(s)+1)
	copy(data, s)
	// final byte should be zero from the initial allocation
	return data
}

// cstrings returns ss as a nil terminated array of C strings.
func cstrings(ss []string) []*byte {
	p := make([]*byte, len(ss)+1)
	for i, s := range ss {
		p[i] = &cstring(s)[0]
	}
	return p
}

// The posix_spawn functions return an error number instead of setting errno, see
// https://pubs.opengroup.org/onlinepubs/9799919799/functions/posix_spawn.html
//
//export posix_spawn
func libc_posix_spawn(pid *int32, path *byte, fileActions *spawnFileActions, attrp *spawnAttr, argv, envp **byte) int32

//export posix_spawnattr_init
func libc_posix_spawnattr_init(sa *spawnAttr) int32

//export posix_spawnattr_destroy
func libc_posix_spawnattr_destroy(sa *spawnAttr) int32

//export posix_spawnattr_setflags
func libc_posix_spawnattr_setflags(sa *spawnAttr, flags int16) int32

// A pgroup of 0 makes the child the leader of a new group, see
// https://pubs.opengroup.org/onlinepubs/9799919799/functions/posix_spawnattr_setpgroup.html
//
//export posix_spawnattr_setpgroup
func libc_posix_spawnattr_setpgroup(sa *spawnAttr, pgroup int32) int32

//export posix_spawn_file_actions_init
func libc_posix_spawn_file_actions_init(fa *spawnFileActions) int32

//export posix_spawn_file_actions_destroy
func libc_posix_spawn_file_actions_destroy(fa *spawnFileActions) int32

// posix_spawn_file_actions_addchdir_np is in musl 1.1.24, glibc 2.29 and macOS 10.15.
//
//export posix_spawn_file_actions_addchdir_np
func libc_posix_spawn_file_actions_addchdir_np(fa *spawnFileActions, path *byte) int32

//export posix_spawn_file_actions_adddup2
func libc_posix_spawn_file_actions_adddup2(fa *spawnFileActions, fd, newfd int32) int32

//export posix_spawn_file_actions_addclose
func libc_posix_spawn_file_actions_addclose(fa *spawnFileActions, fd int32) int32
