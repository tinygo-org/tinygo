package main

import "golang.org/x/sys/unix"

func main() {
	r1, r2 := unix.RawSyscallNoError(unix.SYS_GETPID, 0, 0, 0)
	println(r1, r2)
}
