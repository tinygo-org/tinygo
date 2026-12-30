package builder

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"os"
	"path/filepath"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

func TestTrimPathCFlagsMapTinyGoSource(t *testing.T) {
	for _, tc := range []struct {
		name      string
		overlap   bool
		untrimmed bool
	}{
		{name: "separate"},
		{name: "cache-prefix", overlap: true},
		{name: "untrimmed-separate", untrimmed: true},
		{name: "untrimmed-cache-prefix", overlap: true, untrimmed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CACHE_HOME", home)
			t.Setenv("LocalAppData", home)
			t.Setenv("TINYGOCACHE", "")
			cache := goenv.CacheDir()
			tinygoRoot := filepath.Join(filepath.Dir(cache), "source")
			if tc.overlap {
				tinygoRoot = cache + "-source"
			}
			for _, name := range []string{
				"src/runtime/runtime.go",
				"src/device/arm/arm.go",
			} {
				filename := filepath.Join(tinygoRoot, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filename, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("TINYGOROOT", tinygoRoot)

			source := filepath.Join(tinygoRoot, "probe.c")
			if err := os.WriteFile(source, []byte("int probe(void) { return 1; }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			config := &compileopts.Config{
				Options: &compileopts.Options{TrimPath: !tc.untrimmed, Opt: "0"},
				Target: &compileopts.TargetSpec{
					Triple: "x86_64-unknown-linux-gnu", GOOS: "linux", GOARCH: "amd64",
				},
			}
			objectPath := filepath.Join(home, "probe.o")
			flags := append([]string{"-c", "-o", objectPath, source}, config.CFlags(false)...)
			if err := runCCompiler(flags...); err != nil {
				t.Fatal(err)
			}
			unit := readELFCompileUnit(t, objectPath)
			got, ok := unit.Val(dwarf.AttrName).(string)
			if !ok {
				t.Fatalf("DWARF source path is not a string: %v", unit.Val(dwarf.AttrName))
			}
			want := config.CSourcePath("github.com/tinygo-org/tinygo/probe.c")
			if tc.untrimmed {
				got = filepath.ToSlash(got)
				want = filepath.ToSlash(source)
			}
			if got != want {
				t.Errorf("DWARF source path = %q, want %q", got, want)
			}
		})
	}
}

func readELFCompileUnit(t *testing.T, path string) *dwarf.Entry {
	t.Helper()
	object, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer object.Close()
	debugInfo, err := object.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := debugInfo.Reader().Next()
	if err != nil {
		t.Fatal(err)
	}
	if unit == nil || unit.Tag != dwarf.TagCompileUnit {
		t.Fatalf("expected a DWARF compile unit, got %v", unit)
	}
	return unit
}

// TestTrimPathDebugInfo checks the debug info that TinyGo creates itself.
func TestTrimPathDebugInfo(t *testing.T) {
	t.Parallel()
	result := buildBinary(t, "microbit", "examples/serial", true)
	binary, err := os.ReadFile(result.Executable)
	if err != nil {
		t.Fatal(err)
	}
	sourceDir := filepath.Join(goenv.Get("TINYGOROOT"), "src")
	if bytes.Contains(binary, []byte(sourceDir)) || bytes.Contains(binary, []byte(filepath.ToSlash(sourceDir))) {
		t.Error("trimmed binary contains local runtime source directory")
	}

	file, err := elf.NewFile(bytes.NewReader(binary))
	if err != nil {
		t.Fatal(err)
	}
	if section := file.Section(".tinygo_stacksizes"); section == nil || section.Size == 0 {
		t.Error("missing automatic stack-size data")
	}
	data, err := file.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string]dwarf.Tag{
		"runtime.initAll":          dwarf.TagSubprogram,
		"internal/task.stackSizes": dwarf.TagVariable,
	}
	r := data.Reader()
	for {
		entry, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if entry == nil {
			break
		}
		if name, ok := entry.Val(dwarf.AttrName).(string); ok && missing[name] == entry.Tag {
			delete(missing, name)
		}
	}
	for name, tag := range missing {
		t.Errorf("no DWARF %v for %s", tag, name)
	}
}
