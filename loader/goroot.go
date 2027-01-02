package loader

// This file constructs a new temporary GOROOT directory by merging both the
// standard Go GOROOT and the GOROOT from TinyGo using symlinks.
//
// Most overrides replace whole packages, which have a stable public API. A few
// replace single GOROOT files, or rename one declaration so that a TinyGo file
// can wrap it. Those depend on upstream internals, so the loader fails when a
// named file or declaration is missing instead of building something else.

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

var gorootCreateMutex sync.Mutex

// gorootLinkFormat is part of the cache key. Change it when the way links are
// written changes, so that old cached GOROOTs are not reused.
const gorootLinkFormat = "relative-1"

// GetCachedGoroot creates a new GOROOT by merging both the standard GOROOT and
// the GOROOT from TinyGo using lots of symbolic links.
func GetCachedGoroot(config *compileopts.Config) (string, error) {
	goroot, err := getCachedGoroot(config)
	return goroot.dir, err
}

// cachedGoroot describes a merged GOROOT.
type cachedGoroot struct {
	dir string

	// links maps each entry, relative to dir, to the file or directory it
	// comes from. A generated file maps to the upstream file it was made from.
	links map[string]string

	// generated holds the entries, relative to dir, that are rewritten
	// copies of GOROOT files instead of links.
	generated map[string][]byte
}

// getCachedGoroot is like GetCachedGoroot, but also returns where each entry
// of the merged GOROOT comes from.
func getCachedGoroot(config *compileopts.Config) (cachedGoroot, error) {
	goroot := goenv.Get("GOROOT")
	if goroot == "" {
		return cachedGoroot{}, errors.New("could not determine GOROOT")
	}
	tinygoroot := goenv.Get("TINYGOROOT")
	if tinygoroot == "" {
		return cachedGoroot{}, errors.New("could not determine TINYGOROOT")
	}

	// Find the overrides needed for the goroot.
	overrides := pathsToOverride(config)

	// Resolve the merge links within the goroot.
	merge, err := listGorootMergeLinks(goroot, tinygoroot, overrides)
	if err != nil {
		return cachedGoroot{}, err
	}
	generated, err := listGorootRenamedFiles(goroot, overrides, merge)
	if err != nil {
		return cachedGoroot{}, err
	}
	dir, err := createCachedGoroot(goenv.Get("GOCACHE"), overrides, merge, generated)
	return cachedGoroot{dir: dir, links: merge, generated: generated}, err
}

// gorootCacheKey returns the name of the cached GOROOT for these entries.
// The links depend on linkDir, the real path of the cache directory.
func gorootCacheKey(linkDir string, merge map[string]string, generated map[string][]byte) (string, error) {
	data, err := json.Marshal(struct {
		Format    string
		LinkDir   string
		Links     map[string]string
		Generated map[string][]byte
	}{gorootLinkFormat, linkDir, merge, generated})
	if err != nil {
		return "", err
	}
	hash := sha512.Sum512_256(data)
	return "goroot-" + hex.EncodeToString(hash[:]), nil
}

// createCachedGoroot creates the merged GOROOT for these entries in cacheDir,
// or returns an existing one.
func createCachedGoroot(cacheDir string, overrides map[string]gorootOverride, merge map[string]string, generated map[string][]byte) (string, error) {
	// Create the cache directory if it does not already exist.
	err := os.MkdirAll(cacheDir, 0777)
	if err != nil {
		return "", err
	}

	// Outside Windows the symlinks are relative, because wasmtime refuses to
	// follow absolute symlinks inside a preopened directory.
	var linkDir string
	if runtime.GOOS != "windows" {
		linkDir, err = filepath.EvalSymlinks(cacheDir)
		if err != nil {
			return "", err
		}
	}
	cachedGorootName, err := gorootCacheKey(linkDir, merge, generated)
	if err != nil {
		return "", err
	}

	// Do not try to create the cached GOROOT in parallel, that's only a waste
	// of I/O bandwidth and thus speed. Instead, use a mutex to make sure only
	// one goroutine does it at a time.
	// This is not a way to ensure atomicity (a different TinyGo invocation
	// could be creating the same directory), but instead a way to avoid
	// creating it many times in parallel when running tests in parallel.
	gorootCreateMutex.Lock()
	defer gorootCreateMutex.Unlock()

	// Check if the goroot already exists.
	cachedgoroot := filepath.Join(cacheDir, cachedGorootName)
	if _, err := os.Stat(cachedgoroot); err == nil {
		return cachedgoroot, nil
	}

	// Create a temporary directory to construct the goroot within.
	tmpgoroot, err := os.MkdirTemp(cacheDir, cachedGorootName+".tmp")
	if err != nil {
		return "", err
	}

	// Remove the temporary directory if it wasn't moved to the right place
	// (for example, when there was an error).
	defer os.RemoveAll(tmpgoroot)

	// Create the directory structure.
	// The directories are created in sorted order so that nested directories are created without extra work.
	{
		var dirs []string
		for dir, override := range overrides {
			if override.mode != gorootReplace && override.mode != gorootOmit {
				dirs = append(dirs, filepath.Join(tmpgoroot, "src", dir))
			}
		}
		sort.Strings(dirs)

		for _, dir := range dirs {
			err := os.Mkdir(dir, 0777)
			if err != nil {
				return "", err
			}
		}
	}

	for dst, data := range generated {
		err := os.WriteFile(filepath.Join(tmpgoroot, dst), data, 0666)
		if err != nil {
			return "", err
		}
	}

	// Create all symlinks. Relative links start at the final directory, not at
	// the temporary one.
	linkBase := filepath.Join(linkDir, cachedGorootName)
	for dst, src := range merge {
		if _, ok := generated[dst]; ok {
			continue
		}
		target := src
		if runtime.GOOS != "windows" {
			target, err = filepath.Rel(filepath.Dir(filepath.Join(linkBase, dst)), src)
			if err != nil {
				return "", err
			}
		}
		err := symlink(target, filepath.Join(tmpgoroot, dst))
		if err != nil {
			return "", err
		}
	}

	// Rename the new merged gorooot into place.
	err = os.Rename(tmpgoroot, cachedgoroot)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			// Another invocation of TinyGo also seems to have created a GOROOT.
			// Use that one instead. Our new GOROOT will be automatically
			// deleted by the defer above.
			return cachedgoroot, nil
		}
		if runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission) {
			// On Windows, a rename with a destination directory that already
			// exists does not result in an IsExist error, but rather in an
			// access denied error. To be sure, check for this case by checking
			// whether the target directory exists.
			if _, err := os.Stat(cachedgoroot); err == nil {
				return cachedgoroot, nil
			}
		}
		return "", err
	}
	return cachedgoroot, nil
}

// listGorootMergeLinks searches goroot and tinygoroot for all symlinks that must be created within the merged goroot.
func listGorootMergeLinks(goroot, tinygoroot string, overrides map[string]gorootOverride) (map[string]string, error) {
	goSrc := filepath.Join(goroot, "src")
	tinygoSrc := filepath.Join(tinygoroot, "src")
	merges := make(map[string]string)
	for dir, override := range overrides {
		var err error
		switch override.mode {
		case gorootOmit:
		case gorootReplace:
			// Use the TinyGo version.
			merges[filepath.Join("src", dir)] = filepath.Join(tinygoSrc, dir)
		case gorootMergeSubdirs:
			err = mergeSubdirLinks(merges, goSrc, tinygoSrc, dir, overrides)
		case gorootMergeFiles:
			err = mergeFileLinks(merges, goSrc, tinygoSrc, dir, override, overrides)
		}
		if err != nil {
			return nil, err
		}
	}

	// Merge the special directories from goroot.
	for _, dir := range []string{"bin", "lib", "pkg"} {
		merges[dir] = filepath.Join(goroot, dir)
	}

	// Required starting in Go 1.21 due to https://github.com/golang/go/issues/61928
	if _, err := os.Stat(filepath.Join(goroot, "go.env")); err == nil {
		merges["go.env"] = filepath.Join(goroot, "go.env")
	}

	return merges, nil
}

// mergeSubdirLinks links the TinyGo files of dir if there are any, and the
// GOROOT files otherwise. GOROOT subdirectories are linked unless they are
// overridden themselves.
func mergeSubdirLinks(merges map[string]string, goSrc, tinygoSrc, dir string, overrides map[string]gorootOverride) error {
	tinygoDir := filepath.Join(tinygoSrc, dir)
	tinygoEntries, err := os.ReadDir(tinygoDir)
	if err != nil {
		return err
	}
	var hasTinyGoFiles bool
	for _, e := range tinygoEntries {
		if e.IsDir() {
			continue
		}
		merges[filepath.Join("src", dir, e.Name())] = filepath.Join(tinygoDir, e.Name())
		hasTinyGoFiles = true
	}

	goDir := filepath.Join(goSrc, dir)
	goEntries, err := os.ReadDir(goDir)
	if err != nil {
		return err
	}
	for _, e := range goEntries {
		name := e.Name()
		if _, ok := overrides[path.Join(dir, name)+"/"]; ok {
			// This entry is overridden by TinyGo and merged elsewhere.
			continue
		}
		dst := filepath.Join("src", dir, name)
		if _, ok := merges[dst]; ok {
			continue
		}
		if hasTinyGoFiles && !e.IsDir() {
			// Only merge files from Go if TinyGo does not have any files.
			// Otherwise we'd end up with a weird mix from both Go
			// implementations.
			continue
		}
		merges[dst] = filepath.Join(goDir, name)
	}
	return nil
}

// mergeFileLinks links TinyGo files next to the GOROOT files of dir.
//
// With testsOnly, all TinyGo files and subdirectories are linked, and from
// GOROOT only the *_test.go files and subdirectories. Otherwise only the
// TinyGo files in addFiles are linked, next to every GOROOT entry. In both
// cases the GOROOT files in skipFiles are left out, and a name that exists in
// both trees is an error unless the GOROOT file is skipped.
func mergeFileLinks(merges map[string]string, goSrc, tinygoSrc, dir string, override gorootOverride, overrides map[string]gorootOverride) error {
	tinygoDir := filepath.Join(tinygoSrc, dir)
	if override.testsOnly {
		tinygoEntries, err := os.ReadDir(tinygoDir)
		if err != nil {
			return err
		}
		for _, e := range tinygoEntries {
			name := e.Name()
			if e.IsDir() {
				if _, ok := overrides[path.Join(dir, name)+"/"]; ok {
					continue
				}
			}
			merges[filepath.Join("src", dir, name)] = filepath.Join(tinygoDir, name)
		}
	} else {
		for _, name := range override.addFiles {
			src := filepath.Join(tinygoDir, name)
			if _, err := os.Stat(src); err != nil {
				return fmt.Errorf("goroot merge: TinyGo file %s listed in addFiles: %w", path.Join(dir, name), err)
			}
			merges[filepath.Join("src", dir, name)] = src
		}
	}

	goDir := filepath.Join(goSrc, dir)
	goEntries, err := os.ReadDir(goDir)
	if err != nil && !(override.copyFiles && errors.Is(err, fs.ErrNotExist)) {
		// Alpine ships GOROOT without testdata.
		return err
	}
	goFiles := make(map[string]bool)
	for _, e := range goEntries {
		name := e.Name()
		if !e.IsDir() {
			goFiles[name] = true
		}
		if _, ok := overrides[path.Join(dir, name)+"/"]; ok {
			// This entry is overridden by TinyGo and merged elsewhere.
			continue
		}
		dst := filepath.Join("src", dir, name)
		if e.IsDir() {
			if _, ok := merges[dst]; !ok {
				merges[dst] = filepath.Join(goDir, name)
			}
			continue
		}
		if slices.Contains(override.skipFiles, name) {
			continue
		}
		if override.testsOnly && !strings.HasSuffix(name, "_test.go") && !slices.Contains(override.keepFiles, name) {
			continue
		}
		if _, ok := merges[dst]; ok {
			return fmt.Errorf("goroot merge conflict: %s exists in both TinyGo and upstream Go; rename the TinyGo file or list %q in skipFiles", dst, name)
		}
		merges[dst] = filepath.Join(goDir, name)
	}
	for _, name := range slices.Concat(override.skipFiles, override.keepFiles) {
		// Catch upstream renames instead of silently building something else.
		// Test files may be missing, as Alpine ships GOROOT without them.
		if !goFiles[name] && !strings.HasSuffix(name, "_test.go") {
			return fmt.Errorf("goroot merge: %s listed in the override of %s does not exist in GOROOT", name, dir)
		}
	}
	return nil
}

// listGorootRenamedFiles returns the GOROOT files that are copied or have
// renamed declarations, keyed by their path in the merged GOROOT.
func listGorootRenamedFiles(goroot string, overrides map[string]gorootOverride, merge map[string]string) (map[string][]byte, error) {
	generated := make(map[string][]byte)
	for dir, override := range overrides {
		if override.copyFiles {
			for dst, src := range merge {
				if filepath.Dir(dst) != filepath.Join("src", dir) {
					continue
				}
				data, err := os.ReadFile(src)
				if err != nil {
					return nil, err
				}
				generated[dst] = data
			}
		}
		byFile := make(map[string]map[string]string)
		for _, r := range override.renames {
			if byFile[r.file] == nil {
				byFile[r.file] = make(map[string]string)
			}
			byFile[r.file][r.from] = r.to
		}
		for file, renames := range byFile {
			dst := filepath.Join("src", dir, file)
			src := filepath.Join(goroot, "src", dir, file)
			if merge[dst] != src {
				return nil, fmt.Errorf("goroot merge: %s has renames but is not linked from GOROOT", path.Join(dir, file))
			}
			data, err := os.ReadFile(src)
			if err != nil {
				return nil, err
			}
			data, err = renameDecls(src, data, renames)
			if err != nil {
				return nil, err
			}
			generated[dst] = data
		}
	}
	return generated, nil
}

// renameDecls renames top-level functions without a receiver and constants
// in a Go source file. Only the declaring identifiers change, so build
// constraints, directives and the rest of the file stay as they are.
func renameDecls(filename string, src []byte, renames map[string]string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var idents []*ast.Ident
	add := func(id *ast.Ident) {
		if _, ok := renames[id.Name]; ok {
			idents = append(idents, id)
		}
	}
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				add(decl.Name)
			}
		case *ast.GenDecl:
			if decl.Tok == token.CONST {
				for _, spec := range decl.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						add(name)
					}
				}
			}
		}
	}
	for from := range renames {
		n := 0
		for _, id := range idents {
			if id.Name == from {
				n++
			}
		}
		if n != 1 {
			return nil, fmt.Errorf("%s: found %d top-level funcs or consts named %s to rename, want 1", filename, n, from)
		}
	}

	// The identifiers are in source order, so the offsets only grow.
	out := make([]byte, 0, len(src)+64)
	last := 0
	for _, id := range idents {
		off := fset.Position(id.Pos()).Offset
		out = append(out, src[last:off]...)
		out = append(out, renames[id.Name]...)
		last = off + len(id.Name)
	}
	return append(out, src[last:]...), nil
}

// needsSyscallPackage returns whether the syscall package should be overridden
// with the TinyGo version. This is the case on some targets.
func needsSyscallPackage(buildTags []string) bool {
	for _, tag := range buildTags {
		if tag == "baremetal" || tag == "tinygo.wasm" {
			return true
		}
	}
	return false
}

type gorootOverrideMode uint8

const (
	gorootReplace gorootOverrideMode = iota
	gorootMergeSubdirs
	gorootMergeFiles
	gorootOmit
)

type gorootOverride struct {
	mode      gorootOverrideMode
	testsOnly bool     // gorootMergeFiles: link only *_test.go files from GOROOT
	skipFiles []string // gorootMergeFiles: GOROOT files to leave out
	addFiles  []string // gorootMergeFiles without testsOnly: TinyGo files to link
	keepFiles []string // gorootMergeFiles with testsOnly: GOROOT non-test files to link

	// copyFiles copies the GOROOT files, because go:embed rejects links. The
	// directory must not contain Go files or subdirectories (gorootMergeFiles only).
	copyFiles bool

	// renames lists GOROOT declarations to rename so that a TinyGo file can
	// wrap or replace them (gorootMergeFiles only).
	renames []declRename
}

// declRename renames the top-level function or constant from to to in the
// GOROOT file. References keep the old name, so they use TinyGo's version.
type declRename struct {
	file, from, to string
}

func gorootMergeTestsWith(skipFiles ...string) gorootOverride {
	return gorootOverride{
		mode:      gorootMergeFiles,
		testsOnly: true,
		skipFiles: skipFiles,
	}
}

// keep returns o that also links these GOROOT non-test files.
func (o gorootOverride) keep(files ...string) gorootOverride {
	o.keepFiles = append(slices.Clip(o.keepFiles), files...)
	return o
}

// rename returns o with these declaration renames added.
func (o gorootOverride) rename(renames ...declRename) gorootOverride {
	o.renames = append(slices.Clip(o.renames), renames...)
	return o
}

// addOverride adds an override for dir. Several features may add to the same
// directory if they use the same mode; their file lists are combined.
func addOverride(paths map[string]gorootOverride, dir string, o gorootOverride) {
	old, ok := paths[dir]
	if !ok {
		paths[dir] = o
		return
	}
	if old.mode != o.mode || old.testsOnly != o.testsOnly {
		panic("loader: conflicting goroot overrides for " + dir)
	}
	old.skipFiles = append(slices.Clip(old.skipFiles), o.skipFiles...)
	old.addFiles = append(slices.Clip(old.addFiles), o.addFiles...)
	old.keepFiles = append(slices.Clip(old.keepFiles), o.keepFiles...)
	old.renames = append(slices.Clip(old.renames), o.renames...)
	old.copyFiles = old.copyFiles || o.copyFiles
	paths[dir] = old
}

// pathsToOverride returns the GOROOT directories overridden by TinyGo.
//
// gorootReplace links the TinyGo directory directly, gorootMergeSubdirs merges
// subdirectories, and gorootMergeFiles links named TinyGo files next to the
// GOROOT files, leaving out the GOROOT files in skipFiles. The testsOnly
// variant (gorootMergeTestsWith) keeps TinyGo's implementation while linking
// *_test.go files and subdirectories from GOROOT. gorootOmit leaves the
// directory out of the merged GOROOT.
func pathsToOverride(config *compileopts.Config) map[string]gorootOverride {
	replace := gorootOverride{mode: gorootReplace}
	mergeSubdirs := gorootOverride{mode: gorootMergeSubdirs}
	omit := gorootOverride{mode: gorootOmit}
	paths := map[string]gorootOverride{
		"":                            mergeSubdirs,
		"crypto/":                     mergeSubdirs,
		"crypto/internal/":            mergeSubdirs,
		"crypto/internal/boring/":     mergeSubdirs,
		"crypto/internal/boring/sig/": replace,
		// Go 1.26 added a CPU jitter entropy source for FIPS 140-3 that
		// allocates a 32 MiB global buffer (ScratchBuffer [1<<25]byte).
		// This is fine on systems with virtual memory, but causes RAM
		// overflow on microcontrollers. Replace with a zero-size stub
		// since TinyGo targets never use FIPS jitter entropy.
		"crypto/internal/entropy/":        mergeSubdirs,
		"crypto/internal/entropy/v1.0.0/": replace,
		"crypto/rand/":                    gorootMergeTestsWith(),
		"crypto/tls/":                     replace,
		"crypto/x509/":                    mergeSubdirs,
		"crypto/x509/internal/":           mergeSubdirs,
		"crypto/x509/internal/macos/":     replace,
		"device/":                         replace,
		"examples/":                       replace,
		"internal/":                       mergeSubdirs,
		"internal/abi/":                   replace,
		"internal/bytealg/":               replace,
		"internal/cm/":                    replace,
		"internal/futex/":                 replace,
		"internal/fuzz/":                  replace,
		"internal/itoa/":                  replace,
		"internal/queue/":                 replace,
		"internal/reflectlite/":           replace,
		"internal/gclayout":               replace,
		"internal/task/":                  replace,
		"internal/wasi/":                  replace,
		"machine/":                        replace,
		"net/":                            mergeSubdirs,
		"net/http/":                       mergeSubdirs,
		"net/http/cgi/":                   omit,
		"net/http/fcgi/":                  omit,
		"net/http/httptest/":              replace,
		"net/http/httptrace/":             replace,
		"net/http/httputil/":              replace,
		"net/http/internal/":              replace,
		"net/http/pprof/":                 replace,
		"os/":                             mergeSubdirs,
		"reflect/":                        gorootMergeTestsWith("abi_test.go", "export_test.go", "nih_test.go"),
		"runtime/":                        replace,
		"sync/": gorootMergeTestsWith(
			"export_test.go",
			"map_bench_test.go",
			"map_reference_test.go",
			"map_test.go",
			"oncefunc_test.go",
			"pool_test.go",
		),
		"testing/": gorootMergeTestsWith(
			"allocs_test.go",
			"benchmark_test.go",
			"export_test.go",
			"flag_test.go",
			"loop_test.go",
			"match_test.go",
			"panic_test.go",
			"sub_test.go",
			"testing_test.go",
			"testing_windows_test.go",
		).keep("match.go").rename(declRename{"match.go", "newMatcher", "newMatcherGo"}),
		"tinygo/": replace,
		// The Go 1.26 SWAR code in unicode/utf8 assumes a uintptr of at least
		// 32 bits, so TinyGo replaces ptrSize and word for AVR.
		"unicode/": mergeSubdirs,
		"unicode/utf8/": {
			mode:     gorootMergeFiles,
			addFiles: []string{"utf8_tinygo.go"},
			renames: []declRename{
				{"utf8.go", "ptrSize", "ptrSizeGo"},
				{"utf8.go", "word", "wordGo"},
			},
		},
		"unique/": replace,
	}

	// pow10Tab is 11 kB. The tinygo.pow10 tag replaces the only function that
	// reads it, which is pow10 in Go 1.26 and prescale in later versions.
	if slices.Contains(config.BuildTags(), "tinygo.pow10") {
		strconv := gorootOverride{
			mode:     gorootMergeFiles,
			addFiles: []string{"pow10_tinygo.go", "pow10_tinygo_test.go", "prescale_tinygo.go", "prescale_tinygo_test.go"},
			renames:  []declRename{{"uscale.go", "prescale", "prescaleGo"}},
		}
		if config.GoMinorVersion == 26 {
			strconv.addFiles = []string{"pow10_tinygo.go", "pow10_tinygo_test.go", "pow10_go126_tinygo.go", "pow10_go126_tinygo_test.go"}
			strconv.renames = []declRename{{"math.go", "pow10", "pow10Go"}}
		}
		addOverride(paths, "internal/strconv/", strconv)
		addOverride(paths, "internal/strconv/testdata/", gorootOverride{mode: gorootMergeFiles, copyFiles: true})
	}

	if needsSyscallPackage(config.BuildTags()) {
		paths["internal/poll/"] = replace
		paths["syscall/"] = mergeSubdirs // include syscall/js
		paths["internal/syscall/"] = mergeSubdirs
		paths["internal/syscall/unix/"] = replace
	}

	if useBigmodKernel(config) {
		addOverride(paths, "crypto/internal/fips140/", mergeSubdirs)
		addOverride(paths, "crypto/internal/fips140/bigmod/", gorootOverride{
			mode:      gorootMergeFiles,
			skipFiles: []string{"nat_noasm.go"},
			addFiles:  []string{"nat_tinygo.go"},
		})
	}

	if usesNonhostedTime(config) {
		addOverride(paths, "time/", gorootOverride{
			mode:      gorootMergeFiles,
			skipFiles: []string{"zoneinfo_unix.go", "zoneinfo_unix_test.go"},
			addFiles:  []string{"zoneinfo_tinygo.go", "tzset_tinygo.go", "tzset_tinygo_test.go"},
			renames: []declRename{
				{"zoneinfo.go", "tzset", "tzsetGo"},
				{"zoneinfo_read.go", "LoadLocationFromTZData", "loadLocationFromTZData"},
			},
		})
	}

	return paths
}

// useBigmodKernel returns whether the target has a 32-bit uint and a fast
// 32x32->64 multiply, so the unrolled addMulVVW in TinyGo's bigmod is faster.
func useBigmodKernel(config *compileopts.Config) bool {
	arch, _, _ := strings.Cut(config.Triple(), "-")
	features := strings.Split(config.Features(), ",")
	switch arch {
	case "wasm32", "thumbv7m", "thumbv7em", "thumbv8m.main":
		return true
	case "riscv32":
		return slices.Contains(features, "+m") || slices.Contains(features, "+zmmul")
	case "xtensa":
		return slices.Contains(features, "+mul32high")
	default:
		return false
	}
}

// usesNonhostedTime returns whether the target builds time/zoneinfo_unix.go
// although syscall.Open always fails (src/syscall/syscall_nonhosted.go).
func usesNonhostedTime(config *compileopts.Config) bool {
	tags := config.BuildTags()
	return config.GOOS() == "linux" && (slices.Contains(tags, "baremetal") || slices.Contains(tags, "wasm_unknown"))
}

// symlink creates a symlink or something similar. On Unix-like systems, it
// always creates a symlink. On Windows, it tries to create a symlink and if
// that fails, creates a hardlink or directory junction instead.
//
// Note that while Windows 10 does support symlinks and allows them to be
// created using os.Symlink, it requires developer mode to be enabled.
// Therefore provide a fallback for when symlinking is not possible.
// Unfortunately this fallback only works when TinyGo is installed on the same
// filesystem as the TinyGo cache and the Go installation (which is usually the
// C drive).
func symlink(oldname, newname string) error {
	symlinkErr := os.Symlink(oldname, newname)
	if runtime.GOOS == "windows" && symlinkErr != nil {
		// Fallback for when developer mode is disabled.
		// Note that we return the symlink error even if something else fails
		// later on. This is because symlinks are the easiest to support
		// (they're also used on Linux and MacOS) and enabling them is easy:
		// just enable developer mode.
		st, err := os.Stat(oldname)
		if err != nil {
			return symlinkErr
		}
		if st.IsDir() {
			// Make a directory junction. There may be a way to do this
			// programmatically, but it involves a lot of magic. Use the mklink
			// command built into cmd instead (mklink is a builtin, not an
			// external command).
			err := exec.Command("cmd", "/k", "mklink", "/J", newname, oldname).Run()
			if err != nil {
				return symlinkErr
			}
		} else {
			// Try making a hard link.
			err := os.Link(oldname, newname)
			if err != nil {
				// Making a hardlink failed. Try copying the file as a last
				// fallback.
				inf, err := os.Open(oldname)
				if err != nil {
					return err
				}
				defer inf.Close()
				outf, err := os.Create(newname)
				if err != nil {
					return err
				}
				_, err = io.Copy(outf, inf)
				if cerr := outf.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					os.Remove(newname)
					return err
				}
				// File was copied.
			}
		}
		return nil // success
	}
	return symlinkErr
}
