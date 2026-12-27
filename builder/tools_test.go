package builder

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestCompileGroup checks that one clang process compiles several files with
// the same result as one process for each file.
func TestCompileGroup(t *testing.T) {
	t.Parallel()
	if !hasBuiltinTools {
		t.Skip("requires built-in tools")
	}
	dir := t.TempDir()
	var one, group []string
	flags := []string{"-c", "-Oz", "--target=armv7m-unknown-unknown-eabi"}
	args := slices.Clone(flags)
	for name, source := range map[string]string{
		"a/file": "int a(void) { return 1; }",
		"b/file": "int b(int x) { return x * 3; }",
		"c/file": "int c(int *x) { return *x; }",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".c", []byte(source), 0o666); err != nil {
			t.Fatal(err)
		}
		if err := runCCompiler(slices.Concat(flags, []string{"-o", path + "-one.o", path + ".c"})...); err != nil {
			t.Fatal(err)
		}
		args = append(args, "-o", path+"-group.o", path+".c")
		one = append(one, path+"-one.o")
		group = append(group, path+"-group.o")
	}
	if err := runCCompiler(args...); err != nil {
		t.Fatal(err)
	}
	for i := range one {
		want, err := os.ReadFile(one[i])
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(group[i])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from %s", group[i], one[i])
		}
	}

	// An error in a file that is not the last one must be reported.
	missing := filepath.Join(dir, "missing.c")
	args = slices.Concat(flags, []string{
		"-o", filepath.Join(dir, "missing.o"), missing,
		"-o", group[0], filepath.Join(dir, "a/file.c"),
	})
	if err := runCCompiler(args...); err == nil {
		t.Error("no error for a missing source file")
	}
}
