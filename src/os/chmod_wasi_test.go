//go:build tinygo.wasi

package os_test

import (
	. "os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestChmodRenamed(t *testing.T) {
	tmpDir := t.TempDir()
	oldPath := filepath.Join(tmpDir, "old")
	newPath := filepath.Join(tmpDir, "new")

	f, err := Create(oldPath)
	if err != nil {
		t.Fatalf("create %q: %v", oldPath, err)
	}
	defer f.Close()

	if err := Rename(oldPath, newPath); err != nil {
		// Windows hosts cannot rename an open file.
		t.Skipf("rename: %v", err)
	}
	if err := f.Chmod(0600); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if err := syscall.Fchmod(-1, 0600); err == nil {
		t.Fatalf("Fchmod(-1): got nil, want error")
	}
}
