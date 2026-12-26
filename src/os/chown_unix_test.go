//go:build darwin || (linux && !baremetal && !js && !tinygo.wasi)

package os_test

import (
	. "os"
	"path/filepath"
	"testing"
)

func TestChownRenamed(t *testing.T) {
	tmpDir := t.TempDir()
	oldPath := filepath.Join(tmpDir, "old")
	newPath := filepath.Join(tmpDir, "new")

	f, err := Create(oldPath)
	if err != nil {
		t.Fatalf("create %q: %v", oldPath, err)
	}
	defer f.Close()

	if err := Rename(oldPath, newPath); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := f.Chown(Geteuid(), Getegid()); err != nil {
		t.Fatalf("chown: %v", err)
	}
}
