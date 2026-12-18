//go:build !baremetal && !js && !tinygo.wasi

// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// TODO: Move this back into os_test.go (as upstream has it) when wasi supports chmod

package os_test

import (
	"errors"
	"io/fs"
	. "os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestChmod(t *testing.T) {
	// Chmod
	f := newFile("TestChmod", t)
	defer Remove(f.Name())
	defer f.Close()
	// Creation mode is read write

	fm := FileMode(0456)
	if runtime.GOOS == "windows" {
		fm = FileMode(0444) // read-only file
	}
	if err := Chmod(f.Name(), fm); err != nil {
		t.Fatalf("chmod %s %#o: %s", f.Name(), fm, err)
	}
	checkMode(t, f.Name(), fm)

}

// Since testing syscalls requires a static, predictable environment that has to be controlled
// by the CI, we don't test for success but for failures and verify that the error messages are as expected.
// EACCES is returned when the user does not have the required permissions to change the ownership of the file
// ENOENT is returned when the file does not exist
// ENOTDIR is returned when the file is not a directory
func TestChownErr(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Log("skipping on " + runtime.GOOS)
		return
	}

	var (
		TEST_UID_ROOT = 0
		TEST_GID_ROOT = 0
	)

	f := newFile("TestChown", t)
	defer Remove(f.Name())
	defer f.Close()

	// EACCES
	if err := Chown(f.Name(), TEST_UID_ROOT, TEST_GID_ROOT); err != nil {
		errCmp := fs.PathError{Op: "chown", Path: f.Name(), Err: errors.New("operation not permitted")}
		if errors.Is(err, &errCmp) {
			t.Fatalf("chown(%s, uid=%v, gid=%v): got '%v', want 'operation not permitted'", f.Name(), TEST_UID_ROOT, TEST_GID_ROOT, err)
		}
	}

	// ENOENT
	if err := Chown("invalid", Geteuid(), Getgid()); err != nil {
		errCmp := fs.PathError{Op: "chown", Path: "invalid", Err: errors.New("no such file or directory")}
		if errors.Is(err, &errCmp) {
			t.Fatalf("chown(%s, uid=%v, gid=%v): got '%v', want 'no such file or directory'", f.Name(), Geteuid(), Getegid(), err)
		}
	}
}

func TestLchownErr(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Log("skipping on " + runtime.GOOS)
		return
	}

	var (
		TEST_UID_ROOT = 0
		TEST_GID_ROOT = 0
	)

	f := newFile("TestLchown", t)
	defer Remove(f.Name())
	defer f.Close()
	link := filepath.Join(TempDir(), "TestLchownLink")
	_ = Symlink(f.Name(), link)
	defer Remove(link)

	// EACCES
	if err := Lchown(link, TEST_UID_ROOT, TEST_GID_ROOT); err != nil {
		errCmp := fs.PathError{Op: "lchown", Path: link, Err: errors.New("operation not permitted")}
		if errors.Is(err, &errCmp) {
			t.Fatalf("lchown(%s, uid=%v, gid=%v): got '%v', want 'operation not permitted'", link, TEST_UID_ROOT, TEST_GID_ROOT, err)
		}
	}

	// ENOENT
	if err := Chown("invalid", Geteuid(), Getgid()); err != nil {
		errCmp := fs.PathError{Op: "lchown", Path: "invalid", Err: errors.New("no such file or directory")}
		if errors.Is(err, &errCmp) {
			t.Fatalf("chown(%s, uid=%v, gid=%v): got '%v', want 'no such file or directory'", link, Geteuid(), Getegid(), err)
		}
	}
}

func TestChmodRenamed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cannot rename an open file on windows")
	}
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
	if err := WriteFile(oldPath, nil, 0644); err != nil {
		t.Fatalf("write %q: %v", oldPath, err)
	}
	if err := Chmod(oldPath, 0644); err != nil {
		t.Fatalf("chmod %q: %v", oldPath, err)
	}

	if err := f.Chmod(0600); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	checkMode(t, newPath, 0600)
	checkMode(t, oldPath, 0644)
}

func TestChownRenamed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cannot rename an open file on windows")
	}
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
