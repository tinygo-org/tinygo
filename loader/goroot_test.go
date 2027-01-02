package loader

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
)

// writeTree creates empty files at the given slash-separated paths below root.
func writeTree(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, rel := range paths {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListGorootMergeLinksMergeFiles(t *testing.T) {
	goroot := t.TempDir()
	tinygoroot := t.TempDir()
	writeTree(t, goroot,
		"src/pkg/impl.go",
		"src/pkg/generic.go",
		"src/pkg/generic_test.go",
		"src/pkg/all_test.go",
		"src/pkg/testdata/sample.txt",
		"src/pkg/sub/sub.go",
	)
	writeTree(t, tinygoroot,
		"src/pkg/generic_tinygo.go",
		"src/pkg/impl.go",
		"src/pkg/other_tinygo.go",
		"src/pkg/sub/tinygo.go",
	)
	merge := func(o gorootOverride) (map[string]string, error) {
		return listGorootMergeLinks(goroot, tinygoroot, map[string]gorootOverride{
			"":     {mode: gorootMergeSubdirs},
			"pkg/": o,
		})
	}

	links, err := merge(gorootOverride{
		mode:      gorootMergeFiles,
		skipFiles: []string{"generic.go", "generic_test.go"},
		addFiles:  []string{"generic_tinygo.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	src := func(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	want := map[string]string{
		"src/pkg/generic_tinygo.go": src(tinygoroot, "src/pkg/generic_tinygo.go"),
		"src/pkg/impl.go":           src(goroot, "src/pkg/impl.go"),
		"src/pkg/all_test.go":       src(goroot, "src/pkg/all_test.go"),
		"src/pkg/testdata":          src(goroot, "src/pkg/testdata"),
		"src/pkg/sub":               src(goroot, "src/pkg/sub"),
	}
	for dst, wantSrc := range want {
		if got := links[filepath.FromSlash(dst)]; got != wantSrc {
			t.Errorf("links[%q] = %q, want %q", dst, got, wantSrc)
		}
	}
	for _, dst := range []string{"src/pkg/generic.go", "src/pkg/generic_test.go", "src/pkg/other_tinygo.go"} {
		if got, ok := links[filepath.FromSlash(dst)]; ok {
			t.Errorf("unexpected link %s -> %s", dst, got)
		}
	}

	for _, tc := range []struct {
		name    string
		o       gorootOverride
		wantErr string
	}{
		{"conflict", gorootOverride{mode: gorootMergeFiles, addFiles: []string{"impl.go"}}, "conflict"},
		{"missing skip", gorootOverride{mode: gorootMergeFiles, skipFiles: []string{"renamed.go"}}, "renamed.go"},
		{"missing add", gorootOverride{mode: gorootMergeFiles, addFiles: []string{"absent.go"}}, "absent.go"},
		{"missing keep", gorootMergeTestsWith().keep("absent.go"), "absent.go"},
	} {
		if _, err := merge(tc.o); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: got error %v, want one mentioning %q", tc.name, err, tc.wantErr)
		}
	}

	for _, o := range []gorootOverride{
		gorootMergeTestsWith("absent_test.go"),
		{mode: gorootMergeFiles, skipFiles: []string{"absent_test.go"}},
	} {
		if _, err := merge(o); err != nil {
			t.Errorf("missing test file in skipFiles: %v", err)
		}
	}

	links, err = merge(gorootMergeTestsWith("generic_test.go").keep("generic.go"))
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]string{
		"src/pkg/generic.go":  src(goroot, "src/pkg/generic.go"),
		"src/pkg/all_test.go": src(goroot, "src/pkg/all_test.go"),
		"src/pkg/impl.go":     src(tinygoroot, "src/pkg/impl.go"),
	}
	for dst, wantSrc := range want {
		if got := links[filepath.FromSlash(dst)]; got != wantSrc {
			t.Errorf("testsOnly links[%q] = %q, want %q", dst, got, wantSrc)
		}
	}
	if got, ok := links[filepath.FromSlash("src/pkg/generic_test.go")]; ok {
		t.Errorf("unexpected testsOnly link generic_test.go -> %s", got)
	}
}

func TestAddOverride(t *testing.T) {
	paths := map[string]gorootOverride{}
	addOverride(paths, "pkg/", gorootOverride{mode: gorootMergeFiles, skipFiles: []string{"a.go"}, addFiles: []string{"a_tinygo.go"}})
	addOverride(paths, "pkg/", gorootOverride{mode: gorootMergeFiles, skipFiles: []string{"b.go"}, addFiles: []string{"b_tinygo.go"}, copyFiles: true})
	addOverride(paths, "parent/", gorootOverride{mode: gorootMergeSubdirs})
	addOverride(paths, "parent/", gorootOverride{mode: gorootMergeSubdirs})
	got := paths["pkg/"]
	if !slices.Equal(got.skipFiles, []string{"a.go", "b.go"}) || !slices.Equal(got.addFiles, []string{"a_tinygo.go", "b_tinygo.go"}) || !got.copyFiles {
		t.Errorf("combined override = %+v", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("expected a panic for conflicting modes")
		}
	}()
	addOverride(paths, "parent/", gorootOverride{mode: gorootReplace})
}

func TestPathsToOverrideTime(t *testing.T) {
	for _, tc := range []struct {
		target string
		want   bool
	}{
		{"arduino-uno-r4-wifi", true},
		{"arduino-nano", true},
		{"wasm-unknown", true},
		{"wasip1", false},
		{"wasip2", false},
		{"nintendoswitch", true},
		{"linux/amd64", false},
	} {
		var options compileopts.Options
		if goos, goarch, ok := strings.Cut(tc.target, "/"); ok {
			options.GOOS, options.GOARCH = goos, goarch
		} else {
			options.Target = tc.target
		}
		spec, err := compileopts.LoadTarget(&options)
		if err != nil {
			t.Fatalf("%s: %v", tc.target, err)
		}
		config := &compileopts.Config{Options: &options, Target: spec}
		o, ok := pathsToOverride(config)["time/"]
		if ok != tc.want {
			t.Errorf("%s: time/ overridden = %v, want %v", tc.target, ok, tc.want)
			continue
		}
		if ok && (!slices.Contains(o.skipFiles, "zoneinfo_unix.go") || !slices.Contains(o.addFiles, "zoneinfo_tinygo.go")) {
			t.Errorf("%s: time/ override = %+v", tc.target, o)
		}
	}
}

// TestGetOriginalPathMergedFiles checks that a merged GOROOT file maps back to
// the tree it was linked from, even when the other tree has the same name.
func TestGetOriginalPathMergedFiles(t *testing.T) {
	goroot := t.TempDir()
	tinygoroot := t.TempDir()
	writeTree(t, goroot, "src/pkg/impl.go", "src/pkg/testdata/sample.txt")
	writeTree(t, tinygoroot, "src/pkg/impl.go", "src/pkg/added.go")
	links, err := listGorootMergeLinks(goroot, tinygoroot, map[string]gorootOverride{
		"":     {mode: gorootMergeSubdirs},
		"pkg/": {mode: gorootMergeFiles, addFiles: []string{"added.go"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(t.TempDir(), "goroot")
	p := &Program{goroot: cached, gorootLinks: links}
	for rel, want := range map[string]string{
		"src/pkg/impl.go":             filepath.Join(goroot, "src", "pkg", "impl.go"),
		"src/pkg/added.go":            filepath.Join(tinygoroot, "src", "pkg", "added.go"),
		"src/pkg/testdata/sample.txt": filepath.Join(goroot, "src", "pkg", "testdata", "sample.txt"),
	} {
		if got := p.getOriginalPath(filepath.Join(cached, filepath.FromSlash(rel))); got != want {
			t.Errorf("getOriginalPath(%s) = %q, want %q", rel, got, want)
		}
	}
}

func TestRenameDecls(t *testing.T) {
	src := "//go:build x\n\npackage p\n\n// c is a constant.\nconst c = 4\nconst d = c * 2\n\nfunc f() int { return f2() + c }\n\nfunc f2() int { return 1 }\n\nfunc (T) f() {}\n\ntype T struct{}\n"
	got, err := renameDecls("p.go", []byte(src), map[string]string{"c": "cGo", "f": "fGo"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(src, "const c = 4", "const cGo = 4", 1), "func f() int", "func fGo() int", 1)
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, from := range []string{"missing", "T"} {
		if _, err := renameDecls("p.go", []byte(src), map[string]string{from: "x"}); err == nil {
			t.Errorf("expected an error renaming %s", from)
		}
	}
}

func TestGorootRenamedFiles(t *testing.T) {
	goroot := t.TempDir()
	tinygoroot := t.TempDir()
	writeTree(t, tinygoroot, "src/pkg/wrap_tinygo.go")
	if err := os.MkdirAll(filepath.Join(goroot, "src", "pkg"), 0o700); err != nil {
		t.Fatal(err)
	}
	impl := filepath.Join(goroot, "src", "pkg", "impl.go")
	if err := os.WriteFile(impl, []byte("package pkg\n\nfunc f() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	overrides := func(r declRename) map[string]gorootOverride {
		return map[string]gorootOverride{
			"":     {mode: gorootMergeSubdirs},
			"pkg/": {mode: gorootMergeFiles, addFiles: []string{"wrap_tinygo.go"}, renames: []declRename{r}},
		}
	}
	create := func(o map[string]gorootOverride, cacheDir string) (string, map[string][]byte) {
		t.Helper()
		merge, err := listGorootMergeLinks(goroot, tinygoroot, o)
		if err != nil {
			t.Fatal(err)
		}
		generated, err := listGorootRenamedFiles(goroot, o, merge)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := createCachedGoroot(cacheDir, o, merge, generated)
		if err != nil {
			t.Fatal(err)
		}
		return dir, generated
	}

	cacheDir := t.TempDir()
	dir, generated := create(overrides(declRename{"impl.go", "f", "fGo"}), cacheDir)
	dst := filepath.Join("src", "pkg", "impl.go")
	if got := string(generated[dst]); got != "package pkg\n\nfunc fGo() {}\n" {
		t.Errorf("generated %s = %q", dst, got)
	}
	info, err := os.Lstat(filepath.Join(dir, dst))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("%s mode = %v, want a regular file", dst, info.Mode())
	}

	// The same input reuses the cached GOROOT. A changed rule or upstream
	// source gives a new one.
	if again, _ := create(overrides(declRename{"impl.go", "f", "fGo"}), cacheDir); again != dir {
		t.Errorf("cache miss for unchanged input: %s != %s", again, dir)
	}
	if other, _ := create(overrides(declRename{"impl.go", "f", "fOther"}), cacheDir); other == dir {
		t.Error("changed rename rule reused the cached GOROOT")
	}
	if err := os.WriteFile(impl, []byte("package pkg\n\nfunc f() { _ = 1 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if other, _ := create(overrides(declRename{"impl.go", "f", "fGo"}), cacheDir); other == dir {
		t.Error("changed upstream source reused the cached GOROOT")
	}

	for _, r := range []declRename{{"impl.go", "g", "gGo"}, {"absent.go", "f", "fGo"}} {
		o := overrides(r)
		merge, err := listGorootMergeLinks(goroot, tinygoroot, o)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := listGorootRenamedFiles(goroot, o, merge); err == nil {
			t.Errorf("expected an error for rename %+v", r)
		}
	}
}

func TestGorootMovedCache(t *testing.T) {
	goroot, tinygoroot, parent := t.TempDir(), t.TempDir(), t.TempDir()
	writeTree(t, goroot, "src/pkg/impl.go")
	writeTree(t, tinygoroot, "src/device/arm.go")
	overrides := map[string]gorootOverride{"": {mode: gorootMergeSubdirs}}
	merge, err := listGorootMergeLinks(goroot, tinygoroot, overrides)
	if err != nil {
		t.Fatal(err)
	}
	oldCache := filepath.Join(parent, "old")
	newCache := filepath.Join(parent, "moved", "deeper", "new")
	if _, err := createCachedGoroot(oldCache, overrides, merge, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(newCache), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldCache, newCache); err != nil {
		t.Fatal(err)
	}
	dir, err := createCachedGoroot(newCache, overrides, merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "src", "pkg", "impl.go")); err != nil {
		t.Errorf("GOROOT file in a moved cache: %v", err)
	}
}

func TestUseBigmodKernel(t *testing.T) {
	for _, tc := range []struct {
		target string
		want   bool
	}{
		{"wasip1", true},
		{"wasm-unknown", true},
		{"cortex-m3", true},
		{"cortex-m4", true},
		{"cortex-m33", true},
		{"cortex-m0", false},
		{"cortex-m0plus", false},
		{"esp32c3", true},
		{"esp32", true},
		{"esp8266", false},
		{"atmega328p", false},
		{"riscv-qemu", true},
		{"linux/amd64", false},
	} {
		var options compileopts.Options
		if goos, goarch, ok := strings.Cut(tc.target, "/"); ok {
			options.GOOS, options.GOARCH = goos, goarch
		} else {
			options.Target = tc.target
		}
		spec, err := compileopts.LoadTarget(&options)
		if err != nil {
			t.Fatalf("%s: %v", tc.target, err)
		}
		config := &compileopts.Config{Options: &options, Target: spec}
		if got := useBigmodKernel(config); got != tc.want {
			t.Errorf("useBigmodKernel(%s) = %v, want %v", tc.target, got, tc.want)
		}
	}
}

func TestGorootCopyFiles(t *testing.T) {
	goroot, tinygoroot := t.TempDir(), t.TempDir()
	writeTree(t, goroot, "src/pkg/impl.go", "src/pkg/testdata/in.txt")
	writeTree(t, tinygoroot, "src/pkg/impl_tinygo.go")
	overrides := map[string]gorootOverride{
		"":              {mode: gorootMergeSubdirs},
		"pkg/":          {mode: gorootMergeFiles, addFiles: []string{"impl_tinygo.go"}},
		"pkg/testdata/": {mode: gorootMergeFiles, copyFiles: true},
	}
	create := func() string {
		t.Helper()
		merge, err := listGorootMergeLinks(goroot, tinygoroot, overrides)
		if err != nil {
			t.Fatal(err)
		}
		generated, err := listGorootRenamedFiles(goroot, overrides, merge)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := createCachedGoroot(t.TempDir(), overrides, merge, generated)
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}

	for _, name := range []string{"testdata", "testdata/in.txt"} {
		info, err := os.Lstat(filepath.Join(create(), "src", "pkg", name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			t.Errorf("%s is a link, want a copy", name)
		}
	}

	// Some distributions ship GOROOT without testdata.
	if err := os.RemoveAll(filepath.Join(goroot, "src", "pkg", "testdata")); err != nil {
		t.Fatal(err)
	}
	create()
}

func TestPow10Tag(t *testing.T) {
	for _, tc := range []struct {
		target string
		tags   []string
		want   bool
	}{
		{"pico", nil, false},
		{"pico", []string{"tinygo.pow10"}, true},
		{"microbit", nil, true},
		{"arduino", nil, true},
	} {
		options := &compileopts.Options{Target: tc.target, Tags: tc.tags}
		spec, err := compileopts.LoadTarget(options)
		if err != nil {
			t.Fatalf("%s: %v", tc.target, err)
		}
		config := &compileopts.Config{Options: options, Target: spec}
		if _, got := pathsToOverride(config)["internal/strconv/"]; got != tc.want {
			t.Errorf("%s with tags %v: internal/strconv overridden = %v, want %v", tc.target, tc.tags, got, tc.want)
		}
	}
}
