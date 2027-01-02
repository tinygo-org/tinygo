package builder

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteCacheFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) os.FileInfo {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := writeCacheFile(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, []byte(data)) {
			t.Fatalf("%s contains %q, want %q", name, got, data)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}

	a := write("pkg-a.bc", "same")
	if !os.SameFile(a, write("pkg-b.bc", "same")) {
		t.Error("files with the same contents are not linked")
	}
	if os.SameFile(a, write("pkg-c.bc", "different")) {
		t.Error("files with different contents are linked")
	}
	write("pkg-a.bc", "same") // another process wrote the file first

	// This also truncates the file that later writes link to.
	if err := os.Truncate(filepath.Join(dir, "pkg-b.bc"), 0); err != nil {
		t.Fatal(err)
	}
	write("pkg-d.bc", "same")

	if leftover, _ := filepath.Glob(filepath.Join(dir, "pkg-*.bc?*")); leftover != nil {
		t.Errorf("temporary files remain: %q", leftover)
	}
}
