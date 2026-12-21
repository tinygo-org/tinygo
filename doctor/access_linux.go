package doctor

import (
	"os/user"
	"strconv"

	"golang.org/x/sys/unix"
)

// checkAccess checks read and write access without opening the port, so the
// board is not reset by DTR.
func checkAccess(port string) error {
	return unix.Access(port, unix.R_OK|unix.W_OK)
}

// portGroup returns the group that owns port, or "".
func portGroup(port string) string {
	var st unix.Stat_t
	if unix.Stat(port, &st) != nil {
		return ""
	}
	g, err := user.LookupGroupId(strconv.Itoa(int(st.Gid)))
	if err != nil {
		return ""
	}
	return g.Name
}
