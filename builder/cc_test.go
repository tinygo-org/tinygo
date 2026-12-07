package builder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

func TestCompileCXXFile(t *testing.T) {
	if err := os.MkdirAll(goenv.Get("GOCACHE"), 0o777); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "flags.cpp")
	code := `#if defined(C_ONLY) || !defined(SHARED)
#error incorrect C++ flags
#endif
template <bool enabled> int constant() {
    if constexpr (enabled) {
        return SHARED + CXX_ONLY;
    } else {
        return 0;
    }
}
extern "C" int value(void) { return constant<true>(); }
`
	if err := os.WriteFile(source, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := []string{"-std=c++17", "-DSHARED=23", "-DCXX_ONLY=19"}
	first, err := compileAndCacheCFile(source, dir, flags, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := compileAndCacheCFile(source, dir, flags, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cached != first {
		t.Errorf("cached output = %q, want %q", cached, first)
	}
	flags[2] = "-DCXX_ONLY=20"
	changed, err := compileAndCacheCFile(source, dir, flags, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed == first {
		t.Error("changed C++ flags reused the old cached output")
	}
}

func TestCompileCFileErrorRemovesTempFile(t *testing.T) {
	if err := os.MkdirAll(goenv.Get("GOCACHE"), 0o777); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "valid.c")
	if err := os.WriteFile(source, []byte("int valid(void) { return 0; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pattern := filepath.Join(goenv.Get("GOCACHE"), "tmp-*.bc")
	before, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compileAndCacheCFile(source, dir, []string{"-fno-such-flag"}, nil, nil); err == nil {
		t.Fatal("expected an unknown flag error")
	}
	after, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) > len(before) {
		t.Errorf("failed compile left temporary files in GOCACHE: %v", after)
	}
}

func TestSplitDepFile(t *testing.T) {
	for i, tc := range []struct {
		in  string
		out []string
	}{
		{`deps: foo bar`, []string{"foo", "bar"}},
		{`deps: foo "bar"`, []string{"foo", "bar"}},
		{`deps: "foo" bar`, []string{"foo", "bar"}},
		{`deps: "foo bar"`, []string{"foo bar"}},
		{`deps: "foo bar" `, []string{"foo bar"}},
		{"deps: foo\nbar", []string{"foo"}},
		{"deps: foo \\\nbar", []string{"foo", "bar"}},
		{"deps: foo\\bar \\\nbaz", []string{"foo\\bar", "baz"}},
		{"deps: foo\\bar \\\r\n baz", []string{"foo\\bar", "baz"}}, // Windows uses CRLF line endings
	} {
		out, err := parseDepFile(tc.in)
		if err != nil {
			t.Errorf("test #%d failed: %v", i, err)
			continue
		}
		if !reflect.DeepEqual(out, tc.out) {
			t.Errorf("test #%d failed: expected %#v but got %#v", i, tc.out, out)
			continue
		}
	}
}
