package builder

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"tinygo.org/x/go-llvm"
)

func TestTrimPathGeneratedHeaders(t *testing.T) {
	root := goenv.Get("TINYGOROOT")
	work := t.TempDir()
	t.Setenv("HOME", work)
	t.Setenv("XDG_CACHE_HOME", work)
	t.Setenv("LocalAppData", work)
	roots := []string{filepath.Join(work, "root-a-$HEADER"), filepath.Join(work, "root-b-$BUILDDIR-$GOCACHE")}
	for _, alias := range roots {
		if err := os.Symlink(root, alias); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
	}
	source := filepath.Join(work, "probe.c")
	if err := os.WriteFile(source, []byte("#include <time.h>\nstruct timespec probe;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dependent := Library{
		name: "dependent", needsLibc: true,
		cflags: func(string, string) []string { return nil },
	}
	for _, tc := range []struct {
		name    string
		library *Library
		target  *compileopts.TargetSpec
	}{
		{"musl", &libMusl, &compileopts.TargetSpec{
			Triple: "x86_64-unknown-linux-musl",
			GOOS:   "linux", GOARCH: "amd64", CPU: "x86-64", Libc: "musl",
		}},
		{"wasip1", &libWasiLibc, &compileopts.TargetSpec{
			Triple: "wasm32-unknown-wasi",
			GOOS:   "wasip1", GOARCH: "wasm", CPU: "generic", Libc: "wasi-libc",
			BuildTags: []string{"wasip1"},
		}},
		{"wasip2", &libWasiLibcWasip2, &compileopts.TargetSpec{
			Triple: "wasm32-unknown-wasi",
			GOOS:   "wasip1", GOARCH: "wasm", CPU: "generic", Libc: "wasi-libc",
			BuildTags: []string{"wasip2"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.library == &libWasiLibcWasip2 && llvm.VersionMajor < 22 {
				t.Skip("WASIp2 requires Clang 22 or newer")
			}
			var before *libraryCacheInput
			objects := make(map[string][]byte)
			for i, alias := range roots {
				t.Setenv("TINYGOROOT", alias)
				config := &compileopts.Config{
					Options: &compileopts.Options{TrimPath: true, Opt: "0"},
					Target:  tc.target,
				}
				input, err := tc.library.cacheInput(config)
				if err != nil {
					t.Fatal(err)
				}
				if before != nil {
					if before.key() != input.key() {
						t.Fatal("relocating TinyGo changed the trimmed library cache key")
					}
					if len(before.Sources) != len(input.Sources) || !reflect.DeepEqual(before.GeneratedHeaders, input.GeneratedHeaders) {
						t.Fatal("installation paths changed source or generated-header contents")
					}
					for j, source := range input.Sources {
						if before.Sources[j].Path != source.Path || before.Sources[j].Hash != source.Hash {
							t.Fatal("installation paths changed source contents")
						}
					}
				}
				before = input
				config.LibraryKeys = map[string]string{tc.library.name: input.key()}
				dir := config.LibraryPath(tc.library.name)
				if err := tc.library.prepareHeaders(config.Triple(), dir); err != nil {
					t.Fatal(err)
				}
				headerPath := filepath.Join(work, "include")
				buildDir := filepath.Join(work, "build")
				flags := map[string][]string{
					"cgo": config.CFlags(false),
					"library": expandLibraryCompileArgs(input.compileArgs(),
						filepath.Join(dir, "include"), buildDir),
					"dependent": expandLibraryCompileArgs(dependent.compileArgs(config, config.Triple(),
						headerPath, buildDir, input.resourceDir()), headerPath, buildDir),
				}
				for name, flags := range flags {
					object := filepath.Join(work, name+".o")
					if err := runCCompiler(append(flags, "-c", source, "-o", object)...); err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(object)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Contains(data, []byte("/_/tinygo-cache/"+tc.library.name+"/include")) {
						t.Errorf("%s: missing stable generated-header path", name)
					}
					if bytes.Contains(data, []byte(input.key())) {
						t.Errorf("%s: cache key leaked into the object", name)
					}
					if i != 0 && !bytes.Equal(objects[name], data) {
						t.Errorf("%s: relocating TinyGo changed the trimmed object", name)
					}
					objects[name] = data
				}
			}
		})
	}
}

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
			cache := goenv.Get("GOCACHE")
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
