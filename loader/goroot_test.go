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
}

func TestAddOverride(t *testing.T) {
	paths := map[string]gorootOverride{}
	addOverride(paths, "pkg/", gorootOverride{mode: gorootMergeFiles, skipFiles: []string{"a.go"}, addFiles: []string{"a_tinygo.go"}})
	addOverride(paths, "pkg/", gorootOverride{mode: gorootMergeFiles, skipFiles: []string{"b.go"}, addFiles: []string{"b_tinygo.go"}})
	addOverride(paths, "parent/", gorootOverride{mode: gorootMergeSubdirs})
	addOverride(paths, "parent/", gorootOverride{mode: gorootMergeSubdirs})
	got := paths["pkg/"]
	if !slices.Equal(got.skipFiles, []string{"a.go", "b.go"}) || !slices.Equal(got.addFiles, []string{"a_tinygo.go", "b_tinygo.go"}) {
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
		{"nintendoswitch", false},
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
