package compileopts

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckStackSize(t *testing.T) {
	for _, tc := range []struct {
		triple string
		size   uint64
		valid  bool
	}{
		{"thumbv6m-unknown-unknown-eabi", 0, true},
		{"thumbv6m-unknown-unknown-eabi", 8200, true},
		{"thumbv6m-unknown-unknown-eabi", 8196, false},
		{"armv6-unknown-linux-musleabihf", 8200, true},
		{"mipsel-unknown-linux-musleabihf", 8200, true},
		{"arm64-apple-macosx11.0.0", 8200, false},
		{"aarch64-unknown-linux-musl", 8200, false},
		{"aarch64-unknown-linux-musl", 1 << 40, true},
		{"riscv32-unknown-none", 8200, false},
		{"xtensa", 8200, false},
		{"avr", 264, false},
		{"avr", 256, true},
	} {
		err := CheckStackSize(tc.triple, tc.size)
		if (err == nil) != tc.valid {
			t.Errorf("CheckStackSize(%q, %d) = %v, want valid %v", tc.triple, tc.size, err, tc.valid)
		}
	}
}

func TestLoadTargetStackSize(t *testing.T) {
	for _, tc := range []struct {
		json string
		size uint64
		want string
	}{
		{`{"inherits": ["pico"], "default-stack-size": 8200}`, 0, "<nil>"},
		{`{"inherits": ["pico"], "default-stack-size": 8196}`, 0, "invalid default-stack-size: stack size 8196 must be a multiple of 8 for thumbv6m-unknown-unknown-eabi"},
		{`{"inherits": ["riscv-qemu"], "default-stack-size": 8200}`, 0, "invalid default-stack-size: stack size 8200 must be a multiple of 16 for riscv32-unknown-none"},
		{`{"inherits": ["pico"]}`, 8200, "<nil>"},
		{`{"inherits": ["pico"]}`, 8196, "invalid -stack-size: stack size 8196 must be a multiple of 8 for thumbv6m-unknown-unknown-eabi"},
		{`{"inherits": ["wasip1"]}`, 8200, "invalid -stack-size: stack size 8200 must be a multiple of 16 for wasm32-unknown-wasi"},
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
