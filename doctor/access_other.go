//go:build !linux

package doctor

func checkAccess(port string) error {
	return nil
}

func portGroup(port string) string {
	return ""
}
