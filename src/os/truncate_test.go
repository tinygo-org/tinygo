//go:build darwin || (linux && !baremetal && !js) || tinygo.wasi

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package os_test

import (
	. "os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTruncate(t *testing.T) {
	// Truncate is not supported on Windows or wasi at the moment
	if runtime.GOOS == "windows" || runtime.GOOS == "wasip1" || runtime.GOOS == "wasip2" || runtime.GOOS == "wasip3" {
		t.Logf("skipping test on %s", runtime.GOOS)
		return
	}

	tmpDir := t.TempDir()
	file := filepath.Join(tmpDir, "truncate_test")

	fd, err := Create(file)
	if err != nil {
		t.Fatalf("create %q: got %v, want nil", file, err)
	}
	defer fd.Close()

	// truncate up to 0x100
	if err := fd.Truncate(0x100); err != nil {
		t.Fatalf("truncate %q: got %v, want nil", file, err)
	}

	// check if size is 0x100
	fi, err := Stat(file)
	if err != nil {
		t.Fatalf("stat %q: got %v, want nil", file, err)
	}

	if fi.Size() != 0x100 {
		t.Fatalf("size of %q is %d; want 0x100", file, fi.Size())
	}

	// truncate down to 0x80
	if err := fd.Truncate(0x80); err != nil {
		t.Fatalf("truncate %q: got %v, want nil", file, err)
	}

	// check if size is 0x80
	fi, err = Stat(file)
	if err != nil {
		t.Fatalf("stat %q: got %v, want nil", file, err)
	}

	if fi.Size() != 0x80 {
		t.Fatalf("size of %q is %d; want 0x80", file, fi.Size())
	}
}

func TestTruncateRenamed(t *testing.T) {
	tmpDir := t.TempDir()
	oldPath := filepath.Join(tmpDir, "old")
	newPath := filepath.Join(tmpDir, "new")

	fd, err := Create(oldPath)
	if err != nil {
		t.Fatalf("create %q: got %v, want nil", oldPath, err)
	}
	defer fd.Close()

	if err := Rename(oldPath, newPath); err != nil {
		if strings.HasPrefix(runtime.GOOS, "wasip") {
			// Windows hosts cannot rename an open file.
			t.Skipf("rename: %v", err)
		}
		t.Fatalf("rename: got %v, want nil", err)
	}
	if err := WriteFile(oldPath, []byte("keep"), 0644); err != nil {
		t.Fatalf("write %q: got %v, want nil", oldPath, err)
	}

	if err := fd.Truncate(0x100); err != nil {
		t.Fatalf("truncate: got %v, want nil", err)
	}

	fi, err := Stat(newPath)
	if err != nil {
		t.Fatalf("stat %q: got %v, want nil", newPath, err)
	}
	if fi.Size() != 0x100 {
		t.Fatalf("size of %q is %d; want 0x100", newPath, fi.Size())
	}

	fi, err = Stat(oldPath)
	if err != nil {
		t.Fatalf("stat %q: got %v, want nil", oldPath, err)
	}
	if fi.Size() != 4 {
		t.Fatalf("size of %q is %d; want 4", oldPath, fi.Size())
	}
}
