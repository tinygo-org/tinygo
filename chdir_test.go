package main

import (
	"os"
	"slices"
	"testing"
)

func TestHandleChdirFlag(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name    string
		args    []string
		want    []string
		changed bool
	}{
		{"no arguments", []string{"tinygo", "build"}, []string{"tinygo", "build"}, false},
		{"no flag", []string{"tinygo", "build", "x.go"}, []string{"tinygo", "build", "x.go"}, false},
		{"not first", []string{"tinygo", "build", "x.go", "-C", dir}, []string{"tinygo", "build", "x.go", "-C", dir}, false},
		{"missing directory", []string{"tinygo", "build", "-C"}, []string{"tinygo", "build", "-C"}, false},
		{"-C dir", []string{"tinygo", "build", "-C", dir, "x.go"}, []string{"tinygo", "build", "x.go"}, true},
		{"--C dir", []string{"tinygo", "run", "--C", dir, "x.go"}, []string{"tinygo", "run", "x.go"}, true},
		{"-C=dir", []string{"tinygo", "build", "-C=" + dir, "x.go"}, []string{"tinygo", "build", "x.go"}, true},
		{"--C=dir", []string{"tinygo", "run", "--C=" + dir}, []string{"tinygo", "run"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := t.TempDir()
			t.Chdir(start)
			args := os.Args
			defer func() { os.Args = args }()

			os.Args = slices.Clone(tc.args)
			handleChdirFlag()
			if !slices.Equal(os.Args, tc.want) {
				t.Errorf("os.Args = %q, want %q", os.Args, tc.want)
			}
			wantDir := start
			if tc.changed {
				wantDir = dir
			}
			if !sameDir(t, ".", wantDir) {
				t.Errorf("working directory is not %s", wantDir)
			}
		})
	}
}

// sameDir compares directories and not paths, which can contain symlinks.
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	infoA, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	infoB, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(infoA, infoB)
}
