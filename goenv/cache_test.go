package goenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheDir(t *testing.T) {
	userCacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	defaultDir := filepath.Join(userCacheDir, "tinygo")
	customDir := t.TempDir()
	t.Setenv("GOCACHE", t.TempDir())

	for _, tc := range []struct {
		env, value, dir, err string
	}{
		{env: "", value: defaultDir, dir: defaultDir},
		{env: customDir, value: customDir, dir: customDir},
		{env: "off", value: "off", dir: defaultDir},
		{env: "rel", value: "rel", dir: "rel", err: "TINYGOCACHE is not an absolute path"},
	} {
		t.Setenv("TINYGOCACHE", tc.env)
		if got := Get("TINYGOCACHE"); got != tc.value {
			t.Errorf("TINYGOCACHE=%q: Get returned %q, want %q", tc.env, got, tc.value)
		}
		if got := CacheDir(); got != tc.dir {
			t.Errorf("TINYGOCACHE=%q: CacheDir returned %q, want %q", tc.env, got, tc.dir)
		}
		if got := Get("GOCACHE"); got != tc.dir {
			t.Errorf("TINYGOCACHE=%q: Get(GOCACHE) returned %q, want %q", tc.env, got, tc.dir)
		}
		var msg string
		if err := CheckCacheDir(); err != nil {
			msg = err.Error()
		}
		if msg != tc.err {
			t.Errorf("TINYGOCACHE=%q: CheckCacheDir returned %q, want %q", tc.env, msg, tc.err)
		}
	}
}
