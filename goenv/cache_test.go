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
		env, value, dir string
	}{
		{env: "", value: defaultDir, dir: defaultDir},
		{env: customDir, value: customDir, dir: customDir},
		{env: "off", value: "off", dir: defaultDir},
	} {
		t.Setenv("TINYGOCACHE", tc.env)
		if got := Get("TINYGOCACHE"); got != tc.value {
			t.Errorf("TINYGOCACHE=%q: Get returned %q, want %q", tc.env, got, tc.value)
		}
		if got := CacheDir(); got != tc.dir {
			t.Errorf("TINYGOCACHE=%q: CacheDir returned %q, want %q", tc.env, got, tc.dir)
		}
	}
}
