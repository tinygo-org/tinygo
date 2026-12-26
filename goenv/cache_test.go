package goenv

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestCleanCache(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	t.Setenv("TINYGOCACHE", dir)

	write := func(name string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}

	hash224 := strings.Repeat("0123456789abcdef", 4)[:56]
	hash256 := strings.Repeat("0123456789abcdef", 4)
	rt := "compiler-rt-thumbv6m-unknown-unknown-eabi-cortex-m0plus"
	cached := []string{
		"goroot-" + hash256 + "/src/runtime/runtime.go",
		"pkg-" + hash224 + ".bc",
		"pkg-" + hash224 + ".bc.lock",
		"obj-" + hash224 + ".bc",
		"dep-" + hash224 + ".json",
		hash224 + ".c.lock",
		"thinlto/llvmcache-" + hash224,
		// a library with a lock file, as on most systems
		rt + "/include.tmp123/stdio.h",
		rt + ".lock",
		// a library on a system without file locking
		"picolibc+malloc+trimpath-v2-thumbv6m-unknown-unknown-eabi-cortex-m0plus/lib.a",
	}
	// What a source tree or other files in the same directory could be called.
	kept := []string{
		"notes.txt",
		"Documents/report.txt",
		"musl-1.2.5/src/stdio/printf.c",
		"compiler-rt-main/lib/builtins/addsf3.c",
		"musl/COPYRIGHT",
		"goroot-backup/README",
		"pkg-config.bc",
		"tmp-123.bc/a.jpg",
		"obj-" + strings.Repeat("a", 56) + ".bc/keep",
	}
	for _, name := range append(cached, kept...) {
		write(name)
	}
	// The temporary names, as the builder and loader create them.
	for _, pattern := range []string{"pkg-" + hash224 + ".bc", "dep-" + hash224 + ".json", "tmp-*.bc"} {
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		cached = append(cached, filepath.Base(f.Name()))
	}
	tmpgoroot, err := os.MkdirTemp(dir, "goroot-"+hash256+".tmp")
	if err != nil {
		t.Fatal(err)
	}
	cached = append(cached, filepath.Base(tmpgoroot))
	// A link out of the cache directory with the name of a cache entry.
	target := filepath.Join(outside, "target")
	if err := os.WriteFile(target, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	link := "goroot-" + strings.Repeat("f", 64)
	haveLink := os.Symlink(outside, filepath.Join(dir, link)) == nil

	if err := CleanCache(); err != nil {
		t.Fatal(err)
	}
	for _, name := range cached {
		top := filepath.Join(dir, strings.Split(name, "/")[0])
		if _, err := os.Lstat(top); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s was not removed (err: %v)", top, err)
		}
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("file outside the cache directory was removed: %v", err)
	}
	if haveLink {
		if _, err := os.Lstat(filepath.Join(dir, link)); err != nil {
			t.Errorf("link out of the cache directory was removed: %v", err)
		}
	}

	// A cache with nothing else in it is emptied, not removed.
	empty := t.TempDir()
	t.Setenv("TINYGOCACHE", empty)
	if err := os.WriteFile(filepath.Join(empty, "obj-"+hash224+".bc"), nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := CleanCache(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(empty); err != nil || len(entries) != 0 {
		t.Errorf("cache directory: %d entries left, err: %v", len(entries), err)
	}

	// A missing cache directory is already clean.
	t.Setenv("TINYGOCACHE", filepath.Join(dir, "missing"))
	if err := CleanCache(); err != nil {
		t.Errorf("missing directory: %v", err)
	}

	t.Setenv("TINYGOCACHE", "rel")
	if err := CleanCache(); err == nil {
		t.Error("relative TINYGOCACHE: expected an error")
	}
}
