//go:build linux && !baremetal && !js && !tinygo.wasi

package os_test

import (
	. "os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestGetgroups(t *testing.T) {
	status, err := ReadFile("/proc/self/status")
	if err != nil {
		t.Skip("could not read the process status:", err)
	}
	var want []int
	for line := range strings.Lines(string(status)) {
		if groups, ok := strings.CutPrefix(line, "Groups:"); ok {
			for group := range strings.FieldsSeq(groups) {
				gid, err := strconv.Atoi(group)
				if err != nil {
					t.Fatal(err)
				}
				want = append(want, gid)
			}
		}
	}

	got, err := Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("Getgroups() = %v, want %v", got, want)
	}
}
