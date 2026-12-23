package compileopts

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTargetStackSize(t *testing.T) {
	for _, tc := range []struct {
		json string
		size uint64
		want string
	}{
		{`{"inherits": ["pico"], "default-stack-size": 8208}`, 0, "<nil>"},
		{`{"inherits": ["pico"], "default-stack-size": 8200}`, 0, "invalid default-stack-size: stack size 8200 must be a multiple of 16"},
		{`{"inherits": ["riscv-qemu"], "default-stack-size": 8200}`, 0, "invalid default-stack-size: stack size 8200 must be a multiple of 16"},
		{`{"inherits": ["pico"]}`, 8208, "<nil>"},
		{`{"inherits": ["pico"]}`, 8200, "invalid -stack-size: stack size 8200 must be a multiple of 16"},
		{`{"inherits": ["wasip1"]}`, 8200, "invalid -stack-size: stack size 8200 must be a multiple of 16"},
	} {
		path := filepath.Join(t.TempDir(), "custom.json")
		if err := os.WriteFile(path, []byte(tc.json), 0o666); err != nil {
			t.Fatal(err)
		}
		_, err := LoadTarget(&Options{Target: path, StackSize: tc.size})
		if got := fmt.Sprint(err); got != tc.want {
			t.Errorf("LoadTarget(%s) with stack size %d = %v, want %q", tc.json, tc.size, err, tc.want)
		}
	}
}
