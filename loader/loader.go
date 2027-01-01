package loader

import (
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"iter"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/tinygo-org/tinygo/cgo"
	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

// Program holds all packages and some metadata about the program as a whole.
type Program struct {
	config               *compileopts.Config
	typeChecker          types.Config
	goroot               string            // synthetic GOROOT
	gorootLinks          map[string]string // entries of goroot (relative path) to their source
	gorootGenerated      map[string][]byte // entries of goroot that are rewritten GOROOT files
	workingDir           string
	analysis             bool
	overlay              map[string][]byte
	sources              map[string][]byte
	rewritten            map[string]bool
	typecheckConcurrency chan struct{}

	Packages map[string]*Package
	sorted   []*Package
	fset     *token.FileSet

	packagePaths []recordedPathMapping
	modulePaths  []recordedPathMapping

	// Information obtained during parsing.
	LDFlags []string
}

// PackageJSON is a subset of the JSON struct returned from `go list`.
type PackageJSON struct {
	Dir            string
	ImportPath     string
	Name           string
	ForTest        string
	Root           string
	Standard       bool
	DepOnly        bool
	DefaultGODEBUG string
	Module         struct {
		Path      string
		Main      bool
		Dir       string
		GoMod     string
		GoVersion string
		Version   string // module version, e.g. "v1.2.3" (empty for the main module)
	}

	// Source files
	GoFiles  []string
	CgoFiles []string
	CFiles   []string
	CXXFiles []string

	// Embedded files
	EmbedFiles []string

	// Dependency information
	Imports   []string
	ImportMap map[string]string

	// Error information
	Error *struct {
		ImportStack []string
		Pos         string
		Err         string
	}
}

// PackageJSONFlag returns a go list -json flag naming only the fields of
// PackageJSON. Plain -json makes go1.28 run cgo to compute Stale (#6357).
func PackageJSONFlag() string {
	t := reflect.TypeFor[PackageJSON]()
	names := make([]string, t.NumField())
	for i := range names {
		names[i] = t.Field(i).Name
	}
	return "-json=" + strings.Join(names, ",")
}

// Package holds a loaded package, its imports, and its parsed files.
type Package struct {
	PackageJSON

	program      *Program
	Files        []*ast.File
	FileHashes   map[string][]byte
	CFlags       []string // CFlags used during CGo preprocessing (only set if CGo is used)
	CXXFlags     []string // flags used to compile C++ files
	CGoHeaders   []string // text above 'import "C"' lines
	EmbedGlobals map[string][]*EmbedFile
	Pkg          *types.Package
	info         types.Info
}

type EmbedFile struct {
	Name      string
	Size      uint64
	Hash      string // hash of the file (as a hex string)
	NeedsData bool   // true if this file is embedded as a byte slice
	Data      []byte // contents of this file (only if NeedsData is set)
}

// Load loads the given package with all dependencies (including the runtime
// package). Call .Parse() afterwards to parse all Go files (including CGo
// processing, if necessary).
func Load(config *compileopts.Config, inputPkg string, typeChecker types.Config) (*Program, error) {
	return load(config, []string{inputPkg}, typeChecker, false, nil)
}

func load(config *compileopts.Config, inputs []string, typeChecker types.Config, analysis bool, overlay map[string][]byte) (*Program, error) {
	cached, err := getCachedGoroot(config)
	if err != nil {
		return nil, err
	}
	goroot := cached.dir
	var wd string
	if config.Options.Directory != "" {
		wd = config.Options.Directory
	} else {
		wd, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	if config.TestConfig.StandardPackage {
		wd = filepath.Join(goroot, "src")
	}
	p := &Program{
		config:               config,
		typeChecker:          typeChecker,
		goroot:               goroot,
		gorootLinks:          cached.links,
		gorootGenerated:      cached.generated,
		workingDir:           wd,
		Packages:             make(map[string]*Package),
		fset:                 token.NewFileSet(),
		analysis:             analysis,
		overlay:              overlay,
		sources:              make(map[string][]byte),
		rewritten:            make(map[string]bool),
		typecheckConcurrency: config.Options.Semaphore,
	}
	if p.typecheckConcurrency == nil {
		p.typecheckConcurrency = make(chan struct{}, runtime.GOMAXPROCS(0))
	}

	// List the dependencies of this package, in raw JSON format.
	extraArgs := []string{PackageJSONFlag(), "-deps", "-e"}
	if config.TestConfig.CompileTestBinary {
		extraArgs = append(extraArgs, "-test")
	}
	cleanup, overlayFlag, err := analysisOverlay(goroot, overlay)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	extraArgs = append(extraArgs, overlayFlag...)
	cmd, err := List(config, extraArgs, inputs)
	if err != nil {
		return nil, err
	}
	if config.TestConfig.StandardPackage {
		cmd.Dir = wd
		cmd.Env = append(cmd.Env, "GOWORK=off")
	}
	buf := &bytes.Buffer{}
	cmd.Stdout = buf
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && !analysis {
			cleanup()
			os.Exit(exitErr.ExitCode())
		}
		return nil, fmt.Errorf("failed to run `go list`: %s", err)
	}

	// Parse the returned json from `go list`.
	decoder := json.NewDecoder(buf)
	var pkgErrors []error
	for {
		pkg := &Package{
			program:      p,
			FileHashes:   make(map[string][]byte),
			EmbedGlobals: make(map[string][]*EmbedFile),
			info: types.Info{
				Types:      make(map[ast.Expr]types.TypeAndValue),
				Instances:  make(map[*ast.Ident]types.Instance),
				Defs:       make(map[*ast.Ident]types.Object),
				Uses:       make(map[*ast.Ident]types.Object),
				Implicits:  make(map[ast.Node]types.Object),
				Scopes:     make(map[ast.Node]*types.Scope),
				Selections: make(map[*ast.SelectorExpr]*types.Selection),
			},
		}
		err := decoder.Decode(&pkg.PackageJSON)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		if pkg.Error != nil {
			// There was an error while importing (for example, a circular
			// dependency).
			pos := token.Position{}
			fields := strings.Split(pkg.Error.Pos, ":")
			if len(fields) >= 2 {
				// There is some file/line/column information.
				if n, err := strconv.Atoi(fields[len(fields)-2]); err == nil {
					// Format: filename.go:line:column
					pos.Filename = strings.Join(fields[:len(fields)-2], ":")
					pos.Line = n
					pos.Column, _ = strconv.Atoi(fields[len(fields)-1])
				} else {
					// Format: filename.go:line
					pos.Filename = strings.Join(fields[:len(fields)-1], ":")
					pos.Line, _ = strconv.Atoi(fields[len(fields)-1])
				}
				if abs, err := filepath.Abs(pos.Filename); err == nil {
					// Make the path absolute, so that error messages will be
					// prettier (it will be turned back into a relative path
					// when printing the error).
					pos.Filename = abs
				}
				pos.Filename = p.getOriginalPath(pos.Filename)
			}
			err := scanner.Error{
				Pos: pos,
				Msg: pkg.Error.Err,
			}
			if len(pkg.Error.ImportStack) != 0 {
				pkgErrors = append(pkgErrors, &Error{
					ImportStack: pkg.Error.ImportStack,
					Err:         err,
				})
				continue
			}
			return nil, err
		}
		if config.TestConfig.CompileTestBinary && !analysis {
			// When creating a test binary, `go list` will list two or three
			// packages used for testing the package. The first is the original
			// package as if it were built normally, the second is the same
			// package but with the *_test.go files included. A possible third
			// may be included for _test packages (such as math_test), used to
			// test the external API with no access to internal functions.
			// All packages that are necessary for testing (including the to be
			// tested package with *_test.go files, but excluding the original
			// unmodified package) have a suffix added to the import path, for
			// example the math package has import path "math [math.test]" and
			// test dependencies such as fmt will have an import path of the
			// form "fmt [math.test]".
			// The code below removes this suffix, and if this results in a
			// duplicate (which happens with the to-be-tested package without
			// *.test.go files) the previous package is removed from the list of
			// packages included in this build.
			// This is necessary because the change in import paths results in
			// breakage to //go:linkname. Additionally, the duplicated package
			// slows down the build and so is best removed.
			if pkg.ForTest != "" && strings.HasSuffix(pkg.ImportPath, " ["+pkg.ForTest+".test]") {
				newImportPath := pkg.ImportPath[:len(pkg.ImportPath)-len(" ["+pkg.ForTest+".test]")]
				if _, ok := p.Packages[newImportPath]; ok {
					// Delete the previous package (that this package overrides).
					delete(p.Packages, newImportPath)
					for i, pkg := range p.sorted {
						if pkg.ImportPath == newImportPath {
							p.sorted = append(p.sorted[:i], p.sorted[i+1:]...) // remove element from slice
							break
						}
					}
				}
				pkg.ImportPath = newImportPath
			}
		}
		p.sorted = append(p.sorted, pkg)
		p.Packages[pkg.ImportPath] = pkg
	}

	if len(pkgErrors) != 0 {
		return nil, &Errors{
			Errs: pkgErrors,
		}
	}
	if err := p.checkRenamedFiles(); err != nil {
		return nil, err
	}

	p.initRecordedPaths()
	return p, nil
}

// checkRenamedFiles reports a GOROOT file with renamed declarations that its
// package does not build. Then TinyGo's replacement would not be used as
// intended, usually because upstream changed the build constraints.
func (p *Program) checkRenamedFiles() error {
	for rel := range p.gorootGenerated {
		dir, file := filepath.Split(rel)
		importPath := filepath.ToSlash(strings.TrimSuffix(strings.TrimPrefix(dir, "src"+string(filepath.Separator)), string(filepath.Separator)))
		pkg := p.Packages[importPath]
		if pkg == nil {
			continue
		}
		if !slices.Contains(pkg.GoFiles, file) {
			return fmt.Errorf("%s has renamed declarations but is not part of package %s for this target", file, importPath)
		}
	}
	return nil
}

// getOriginalPath looks whether this path is in the generated GOROOT and if so,
// replaces the path with the original path (in GOROOT or TINYGOROOT). Otherwise
// the input path is returned.
func (p *Program) getOriginalPath(path string) string {
	originalPath := path
	if strings.HasPrefix(path, p.goroot+string(filepath.Separator)) {
		// Use the link that contains this path. The name alone can't tell
		// which tree a file came from when both trees have it, and on Windows
		// the link may be a copy.
		for dir := path[len(p.goroot)+1:]; dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
			if src, ok := p.gorootLinks[dir]; ok {
				return filepath.Join(src, path[len(p.goroot)+1+len(dir):])
			}
		}

		// The path is a directory created in the synthetic GOROOT, so it has
		// no single source. Prefer TinyGo's directory if there is one.
		relpath := path[len(filepath.Join(p.goroot, "src"))+1:]
		realgorootPath := filepath.Join(goenv.Get("GOROOT"), "src", relpath)
		if _, err := os.Stat(realgorootPath); err == nil {
			originalPath = realgorootPath
		}
		maybeInTinyGoRoot := false
		for prefix := range pathsToOverride(p.config) {
			if runtime.GOOS == "windows" {
				prefix = strings.ReplaceAll(prefix, "/", "\\")
			}
			if !strings.HasPrefix(relpath, prefix) {
				continue
			}
			maybeInTinyGoRoot = true
		}
		if maybeInTinyGoRoot {
			tinygoPath := filepath.Join(goenv.Get("TINYGOROOT"), "src", relpath)
			if _, err := os.Stat(tinygoPath); err == nil {
				originalPath = tinygoPath
			}
		}
	}
	return originalPath
}

// Sorted returns a list of all packages, sorted in a way that no packages come
// before the packages they depend upon.
func (p *Program) Sorted() []*Package {
	return p.sorted
}

// StripVarInitializer removes the package-level initializer for the named
// variable from the type info. This prevents go/ssa from emitting an init
// store for it, leaving the global zero-initialized in the IR. An external
// value (e.g. from -ldflags -X via makeGlobalsModule) can then be linked in
// at final link time without any runtime init overwriting it.
//
// Must be called after Parse() (typechecking populates InitOrder) and before
// LoadSSA() (which consumes InitOrder to build the package init function).
//
// Only 1:1 var initializers (var x = expr) are matched. Multi-variable
// initializers (var x, y = f()) are left untouched.
func (p *Package) StripVarInitializer(name string) {
	n := 0
	for _, init := range p.info.InitOrder {
		if len(init.Lhs) == 1 && init.Lhs[0].Name() == name {
			continue // drop this initializer
		}
		p.info.InitOrder[n] = init
		n++
	}
	p.info.InitOrder = p.info.InitOrder[:n]
}

// MainPkg returns the last package in the Sorted() slice. This is the main
// package of the program.
func (p *Program) MainPkg() *Package {
	return p.sorted[len(p.sorted)-1]
}

// Parse parses all packages and typechecks them.
//
// The returned error may be an Errors error, which contains a list of errors.
// Independent packages are checked concurrently, but errors are returned in
// Sorted order.
//
// Idempotent.
func (p *Program) Parse() error {
	// Parse all packages.
	// Keep this sequential because parsing CGo packages appends linker flags
	// to Program.LDFlags in dependency order.
	for _, pkg := range p.sorted {
		err := pkg.Parse()
		if err != nil {
			return err
		}
	}

	return p.check()
}

func (p *Program) check() error {
	if cap(p.typecheckConcurrency) == 0 {
		return errors.New("cannot run 0 jobs at a time")
	}
	if cap(p.typecheckConcurrency) == 1 || len(p.sorted) < 2 {
		for _, pkg := range p.sorted {
			p.typecheckConcurrency <- struct{}{}
			err := pkg.Check()
			<-p.typecheckConcurrency
			if err != nil {
				return err
			}
		}
		return nil
	}
	checker := p.typeChecker
	if checker.Sizes != nil {
		checker.Sizes = &lockedSizes{Sizes: checker.Sizes}
	}

	type checkJob struct {
		pkg    *Package
		index  int
		deps   []*checkJob
		done   chan struct{}
		err    error
		failed bool
	}
	jobs := make(map[*Package]*checkJob, len(p.sorted))
	for i, pkg := range p.sorted {
		jobs[pkg] = &checkJob{pkg: pkg, index: i, done: make(chan struct{})}
	}
	for _, pkg := range p.sorted {
		job := jobs[pkg]
		for _, file := range pkg.Files {
			for _, spec := range file.Imports {
				importPath, err := strconv.Unquote(spec.Path.Value)
				if err != nil || importPath == "unsafe" {
					continue
				}
				dep := jobs[p.Packages[pkg.resolveImportPath(importPath)]]
				if dep != nil && !slices.Contains(job.deps, dep) {
					if dep.index >= job.index {
						return fmt.Errorf("package dependency order changed (%s imports %s), retry the build", pkg.ImportPath, dep.pkg.ImportPath)
					}
					job.deps = append(job.deps, dep)
				}
			}
		}
	}
	for _, pkg := range p.sorted {
		job := jobs[pkg]
		go func() {
			defer close(job.done)
			for _, dep := range job.deps {
				<-dep.done
				if dep.failed {
					job.failed = true
					return
				}
			}
			p.typecheckConcurrency <- struct{}{}
			job.err = job.pkg.check(checker)
			job.failed = job.err != nil
			<-p.typecheckConcurrency
		}()
	}
	var firstError error
	for _, pkg := range p.sorted {
		job := jobs[pkg]
		<-job.done
		if firstError == nil && job.err != nil {
			firstError = job.err
		}
	}
	return firstError
}

type lockedSizes struct {
	types.Sizes
	mu sync.Mutex
}

func (s *lockedSizes) Alignof(typ types.Type) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Sizes.Alignof(typ)
}

func (s *lockedSizes) Offsetsof(fields []*types.Var) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.Sizes.Offsetsof(fields))
}

func (s *lockedSizes) Sizeof(typ types.Type) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Sizes.Sizeof(typ)
}

// OriginalDir returns the real directory name. It is the same as p.Dir except
// that if it is part of the cached GOROOT, its real location is returned.
func (p *Package) OriginalDir() string {
	return strings.TrimSuffix(p.program.getOriginalPath(p.Dir+string(os.PathSeparator)), string(os.PathSeparator))
}

// OriginalSourceDirs returns the real directories of the package's Go files.
// A package in a merged GOROOT directory has files in both GOROOT and
// TINYGOROOT.
func (p *Package) OriginalSourceDirs() []string {
	var dirs []string
	for _, files := range [][]string{p.GoFiles, p.CgoFiles} {
		for _, name := range files {
			if !filepath.IsAbs(name) {
				name = filepath.Join(p.Dir, name)
			}
			dir := filepath.Dir(p.program.getOriginalPath(name))
			if !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
}

// OriginalModuleDir returns the real module directory.
func (p *Package) OriginalModuleDir() string {
	if p.Module.Dir != "" {
		return strings.TrimSuffix(p.program.getOriginalPath(p.Module.Dir+string(os.PathSeparator)), string(os.PathSeparator))
	}
	if p.Module.Path == "" && p.Root != "" {
		root := filepath.Join(p.Root, "src")
		return strings.TrimSuffix(p.program.getOriginalPath(root+string(os.PathSeparator)), string(os.PathSeparator))
	}
	if p.Module.Path != "" {
		importPath := p.sourceImportPath()
		rel := "."
		if importPath != p.Module.Path {
			rel = strings.TrimPrefix(importPath, p.Module.Path+"/")
		}
		if rel == "." || rel != importPath {
			dir := p.OriginalDir()
			if rel != "." {
				for range strings.SplitSeq(rel, "/") {
					dir = filepath.Dir(dir)
				}
			}
			return dir
		}
	}
	return p.OriginalDir()
}

// RecordedModuleDir returns the module directory to record in the output.
func (p *Package) RecordedModuleDir() string {
	if !p.program.config.TrimPath() {
		return p.OriginalModuleDir()
	}
	if p.Module.Path == "" {
		if p.Root != "" {
			return "."
		}
		return p.RecordedDir()
	}
	if p.Module.Version != "" {
		return p.Module.Path + "@" + p.Module.Version
	}
	return p.Module.Path
}

// RecordedDir returns the source directory to record in the output.
func (p *Package) RecordedDir() string {
	if !p.program.config.TrimPath() {
		return p.OriginalDir()
	}
	if p.Module.Path != "" && p.Module.Version != "" {
		return path.Join(p.Module.Path+"@"+p.Module.Version, strings.TrimPrefix(p.sourceImportPath(), p.Module.Path))
	}
	return p.sourceImportPath()
}

func (p *Package) sourceImportPath() string {
	if p.ForTest != "" && p.ImportPath == p.ForTest+"_test" {
		return p.ForTest
	}
	if p.program.config.TestConfig.CompileTestBinary && p == p.program.MainPkg() {
		return strings.TrimSuffix(p.ImportPath, ".test")
	}
	return p.ImportPath
}

type recordedPathMapping struct {
	original string
	recorded string
}

func (p *Program) initRecordedPaths() {
	if !p.config.TrimPath() {
		return
	}
	packages := make(map[recordedPathMapping]struct{})
	modules := make(map[recordedPathMapping]struct{})
	for _, pkg := range p.Packages {
		packages[recordedPathMapping{pkg.OriginalDir(), pkg.RecordedDir()}] = struct{}{}
		modules[recordedPathMapping{pkg.OriginalModuleDir(), pkg.RecordedModuleDir()}] = struct{}{}
	}
	sorted := func(paths map[recordedPathMapping]struct{}) []recordedPathMapping {
		result := make([]recordedPathMapping, 0, len(paths))
		for mapping := range paths {
			mapping.original = filepath.Clean(mapping.original)
			result = append(result, mapping)
		}
		slices.SortFunc(result, func(a, b recordedPathMapping) int {
			if len(a.original) != len(b.original) {
				return len(b.original) - len(a.original)
			}
			return strings.Compare(a.recorded, b.recorded)
		})
		return result
	}
	p.packagePaths = sorted(packages)
	p.modulePaths = sorted(modules)
}

// RecordedPath returns the source path to record in the output.
func (p *Package) RecordedPath(filename string) string {
	if !p.program.config.TrimPath() {
		return filename
	}
	if filepath.Base(filename) == "!cgo.go" {
		return path.Join(p.RecordedDir(), "!cgo.go")
	}
	if p.program.config.TestConfig.CompileTestBinary {
		if slices.Contains(p.program.MainPkg().GoFiles, filename) {
			return "_testmain.go"
		}
	}
	for _, root := range []string{
		filepath.Join(p.program.goroot, "src"),
		filepath.Join(goenv.Get("GOROOT"), "src"),
		filepath.Join(goenv.Get("TINYGOROOT"), "src"),
	} {
		rel, err := filepath.Rel(root, filename)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}

	cleanFilename := filepath.Clean(filename)
	if recorded := matchRecordedPath(cleanFilename, p.program.packagePaths); recorded != "" {
		return recorded
	}
	if recorded := matchRecordedPath(cleanFilename, p.program.modulePaths); recorded != "" {
		return recorded
	}
	if filepath.IsAbs(filename) {
		return filename
	}
	return filepath.ToSlash(filename)
}

func matchRecordedPath(filename string, paths []recordedPathMapping) string {
	var recordedPath string
	var matchedDirLength int
	for _, mapping := range paths {
		dir := mapping.original
		if len(dir) < matchedDirLength {
			break
		}
		// On Unix, an absolute path is only in dir if dir is a prefix of it.
		if filepath.Separator == '/' && filepath.IsAbs(dir) && !strings.HasPrefix(filename, dir) {
			continue
		}
		rel, err := filepath.Rel(dir, filename)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		candidate := path.Join(mapping.recorded, filepath.ToSlash(rel))
		if len(dir) > matchedDirLength || len(dir) == matchedDirLength && candidate < recordedPath {
			matchedDirLength = len(dir)
			recordedPath = candidate
		}
	}
	return recordedPath
}

// DebugPrefixMap returns the Clang flag that maps this package to its recorded
// source directory.
func (p *Package) DebugPrefixMap() string {
	dir := strings.TrimSuffix(p.OriginalModuleDir(), string(filepath.Separator)) + string(filepath.Separator)
	return "-ffile-prefix-map=" + dir + "=" + p.program.config.CSourcePath(p.RecordedModuleDir()) + "/"
}

// RecordedCFlags returns C flags with path options rewritten to use recorded
// paths.
func (p *Package) RecordedCFlags() []string {
	if !p.program.config.TrimPath() {
		return p.CFlags
	}
	return compileopts.RewriteCFlags(p.CFlags, p.recordedCFlagPath)
}

func (p *Package) recordedCFlagPath(filename string) string {
	if recorded := p.RecordedPath(filename); recorded != filename {
		return recorded
	}
	for _, root := range []struct{ from, to string }{
		{p.OriginalModuleDir(), p.RecordedModuleDir()},
		{goenv.Get("TINYGOROOT"), "github.com/tinygo-org/tinygo"},
		{goenv.Get("GOCACHE"), "tinygo-cache"},
	} {
		rel, err := filepath.Rel(root.from, filename)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return path.Join(root.to, filepath.ToSlash(rel))
		}
	}
	return filename
}

// parseFile is a wrapper around parser.ParseFile.
func (p *Package) parseFile(path string, mode parser.Mode) (*ast.File, error) {
	originalPath := p.program.getOriginalPath(path)
	if p.program.analysis {
		resolved, err := analysisPath(path)
		if err != nil {
			return nil, fmt.Errorf("resolve analysis source %q: %w", path, err)
		}
		originalPath = resolved
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if replacement, ok := p.program.overlay[originalPath]; ok {
		data = replacement
	}
	if p.program.analysis {
		if previous, exists := p.program.sources[originalPath]; exists && !bytes.Equal(previous, data) {
			return nil, fmt.Errorf("%s changed during package loading", originalPath)
		}
		p.program.sources[originalPath] = data
	}
	if rel, err := filepath.Rel(p.program.goroot, path); err == nil && p.program.gorootGenerated[rel] != nil {
		// The upstream file with renamed declarations. Positions still point
		// to the upstream file, so keep analysis fixes away from it.
		p.program.rewritten[originalPath] = true
	}
	sum := sha512.Sum512_224(data)
	p.FileHashes[originalPath] = sum[:]
	return parser.ParseFile(p.program.fset, originalPath, data, mode)
}

// Parse parses and typechecks this package.
//
// Idempotent.
func (p *Package) Parse() error {
	if len(p.Files) != 0 {
		return nil // nothing to do (?)
	}

	// Load the AST.
	if p.ImportPath == "unsafe" {
		// Special case for the unsafe package, which is defined internally by
		// the types package.
		p.Pkg = types.Unsafe
		return nil
	}

	files, err := p.parseFiles()
	if err != nil {
		return err
	}
	p.Files = files

	return nil
}

// Check runs the package through the typechecker. The package must already be
// loaded and all dependencies must have been checked already.
//
// Idempotent.
func (p *Package) Check() error {
	return p.check(p.program.typeChecker)
}

func (p *Package) check(checker types.Config) error {
	if p.Pkg != nil {
		return nil // already typechecked
	}

	// Prepare some state used during type checking.
	var typeErrors []error
	checker.Error = func(err error) {
		typeErrors = append(typeErrors, err)
	}
	checker.Importer = p
	if p.Module.GoVersion != "" {
		// Setting the Go version for a module makes sure the type checker
		// errors out on language features not supported in that particular
		// version.
		checker.GoVersion = "go" + p.Module.GoVersion
	} else {
		// Version is not known, so use the currently installed Go version.
		// This is needed for `tinygo run` for example.
		// Normally we'd use goenv.GorootVersionString(), but for compatibility
		// with Go 1.20 and below we need a version in the form of "go1.12" (no
		// patch version).
		major, minor, err := goenv.GetGorootVersion()
		if err != nil {
			return err
		}
		checker.GoVersion = fmt.Sprintf("go%d.%d", major, minor)
	}
	p.info.FileVersions = make(map[*ast.File]string)

	// Do typechecking of the package.
	packageName := p.ImportPath
	if p.program.analysis {
		packageName = analysisImportPath(packageName)
	} else if p == p.program.MainPkg() && (!p.program.config.TestConfig.CompileTestBinary || strings.HasSuffix(p.ImportPath, ".test")) {
		if p.Name != "main" {
			return &Errors{p, []error{
				scanner.Error{
					Pos: p.program.fset.Position(p.Files[0].Name.Pos()),
					Msg: fmt.Sprintf("expected main package to have name \"main\", not %#v", p.Name),
				},
			}}
		}
		packageName = "main"
	}
	typesPkg, err := checker.Check(packageName, p.program.fset, p.Files, &p.info)
	if err != nil {
		if len(typeErrors) != 0 {
			// Got type errors, so return them.
			return &Errors{p, typeErrors}
		}
		// Rare, for example a TinyGo built with an older Go than the program needs.
		return &Errors{p, []error{err}}
	}
	p.Pkg = typesPkg

	p.extractEmbedLines(checker.Error)
	if len(typeErrors) != 0 {
		return &Errors{p, typeErrors}
	}

	return nil
}

// parseFiles parses the loaded list of files and returns this list.
func (p *Package) parseFiles() ([]*ast.File, error) {
	var files []*ast.File
	var fileErrs []error

	// Parse all files (including CgoFiles).
	parseFile := func(file string) {
		if !filepath.IsAbs(file) {
			file = filepath.Join(p.Dir, file)
		}
		f, err := p.parseFile(file, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			fileErrs = append(fileErrs, err)
			return
		}
		files = append(files, f)
	}
	for _, file := range p.GoFiles {
		parseFile(file)
	}
	for _, file := range p.CgoFiles {
		parseFile(file)
	}

	// Do CGo processing.
	// This is done when there are any CgoFiles at all. In that case, len(files)
	// should be non-zero. However, if len(GoFiles) == 0 and len(CgoFiles) == 1
	// and there is a syntax error in a CGo file, len(files) may be 0. Don't try
	// to call cgo.Process in that case as it will only cause issues.
	if len(p.CgoFiles) != 0 && len(files) != 0 {
		originals := make(map[*ast.File]string)
		if p.program.analysis {
			for _, file := range files {
				var text bytes.Buffer
				if err := printer.Fprint(&text, p.program.fset, file); err != nil {
					return nil, err
				}
				originals[file] = text.String()
			}
		}
		var initialCFlags []string
		initialCFlags = append(initialCFlags, p.program.config.CFlags(true)...)
		initialCFlags = append(initialCFlags, "-I"+p.Dir)
		if p.program.config.TrimPath() {
			initialCFlags = append(initialCFlags,
				p.DebugPrefixMap(),
				compileopts.FilePrefixMap(filepath.Join(p.program.goroot, "src"), p.program.config.CSourcePath(".")),
			)
		}
		var env cgo.Flags
		for _, v := range []struct {
			name  string
			flags *[]string
		}{
			{"CGO_CPPFLAGS", &env.CPPFlags},
			{"CGO_CFLAGS", &env.CFlags},
			{"CGO_CXXFLAGS", &env.CXXFlags},
		} {
			flags, err := goenv.SplitFlags(goenv.Get(v.name))
			if err != nil {
				return nil, fmt.Errorf("failed to split %s: %w", v.name, err)
			}
			*v.flags = flags
		}
		// LLVM 15's driver changes the process cwd. Set only FileManager's cwd.
		// See clang/lib/Driver/Driver.cpp and clang/lib/Basic/FileManager.cpp.
		parseFlags := append(append([]string(nil), initialCFlags...), "-Xclang", "-working-directory", "-Xclang", p.Dir)
		generated, headerCode, cflags, cxxflags, ldflags, accessedFiles, errs := cgo.Process(
			files,
			p.program.workingDir,
			p.ImportPath,
			p.program.fset,
			parseFlags,
			env,
			p.program.config.GOOS(),
			p.program.config.GOARCH(),
			p.program.config.BuildTags(),
		)
		for file, original := range originals {
			var text bytes.Buffer
			if err := printer.Fprint(&text, p.program.fset, file); err != nil {
				return nil, err
			}
			if original != text.String() {
				p.program.rewritten[p.program.fset.File(file.FileStart).Name()] = true
			}
		}
		p.CFlags = slices.Concat(initialCFlags, cflags)
		p.CXXFlags = slices.Concat(initialCFlags, cxxflags)
		p.CGoHeaders = headerCode
		maps.Copy(p.FileHashes, accessedFiles)
		if errs != nil {
			fileErrs = append(fileErrs, errs...)
		}
		files = append(files, generated...)
		p.program.LDFlags = append(p.program.LDFlags, ldflags...)
	}

	// Only return an error after CGo processing, so that errors in parsing and
	// CGo can be reported together.
	if len(fileErrs) != 0 {
		return nil, &Errors{p, fileErrs}
	}

	return files, nil
}

// extractEmbedLines finds all //go:embed lines in the package and matches them
// against EmbedFiles from `go list`.
func (p *Package) extractEmbedLines(addError func(error)) {
	for _, file := range p.Files {
		// Check for an `import "embed"` line at the start of the file.
		// //go:embed lines are only valid if the given file itself imports the
		// embed package. It is not valid if it is only imported in a separate
		// Go file.
		hasEmbed := slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
			importPath, err := strconv.Unquote(spec.Path.Value)
			return err == nil && importPath == "embed"
		})

		// Find the variable of each //go:embed comment.
		var specs []*ast.ValueSpec
		directives := make(map[*ast.ValueSpec][]*ast.Comment)
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if comment.Text != "//go:embed" && !strings.HasPrefix(comment.Text, "//go:embed ") {
					continue
				}
				spec := p.embedSpec(file, comment.Slash)
				if spec == nil {
					addError(types.Error{
						Fset: p.program.fset,
						Pos:  comment.Pos() + 2,
						Msg:  "misplaced //go:embed directive",
					})
					continue
				}
				if !hasEmbed {
					addError(types.Error{
						Fset: p.program.fset,
						Pos:  comment.Pos() + 2,
						Msg:  "//go:embed only allowed in Go files that import \"embed\"",
					})
					continue
				}
				if directives[spec] == nil {
					specs = append(specs, spec)
				}
				directives[spec] = append(directives[spec], comment)
			}
		}

		for _, spec := range specs {
			var allPatterns []embedPattern
			for _, comment := range directives[spec] {
				text := strings.TrimSpace(comment.Text)
				args := strings.TrimSpace(text[len("//go:embed"):])
				if args == "" {
					addError(types.Error{
						Fset: p.program.fset,
						Pos:  comment.Pos() + 2,
						Msg:  "usage: //go:embed pattern...",
					})
					continue
				}
				argsPos := comment.Slash + token.Pos(len(text)-len(args))
				for pattern, err := range p.parseGoEmbed(args, argsPos) {
					if err != nil {
						addError(err)
						break
					}
					allPatterns = append(allPatterns, pattern)
				}
			}
			if len(allPatterns) == 0 {
				continue
			}

			// This is a //go:embed global. Do a few more checks.
			if len(spec.Names) != 1 {
				addError(types.Error{
					Fset: p.program.fset,
					Pos:  spec.Names[1].NamePos,
					Msg:  "//go:embed cannot apply to multiple vars",
				})
				continue
			}
			if spec.Values != nil {
				addError(types.Error{
					Fset: p.program.fset,
					Pos:  spec.Values[0].Pos(),
					Msg:  "//go:embed cannot apply to var with initializer",
				})
				continue
			}
			globalName := spec.Names[0].Name
			globalType := p.info.Defs[spec.Names[0]].Type()
			valid, byteSlice := isValidEmbedType(globalType)
			if !valid {
				addError(types.Error{
					Fset: p.program.fset,
					Pos:  spec.Type.Pos(),
					Msg:  "//go:embed cannot apply to var of type " + globalType.String(),
				})
			}
			if globalName == "_" {
				continue
			}

			// Match all //go:embed patterns against the embed files
			// provided by `go list`.
			for _, name := range p.EmbedFiles {
				for _, ep := range allPatterns {
					if ep.Match(name) {
						p.EmbedGlobals[globalName] = append(p.EmbedGlobals[globalName], &EmbedFile{
							Name:      name,
							NeedsData: byteSlice,
						})
						break
					}
				}
			}
		}
	}
}

// embedSpec returns the package-level variable that follows a //go:embed
// comment at pos, or nil if the comment is misplaced.
func (p *Package) embedSpec(file *ast.File, pos token.Pos) *ast.ValueSpec {
	line := func(pos token.Pos) int {
		return p.program.fset.PositionFor(pos, false).Line
	}
	prev := file.Name.End() // end of the code before the comment
	for _, decl := range file.Decls {
		if decl.End() <= pos {
			prev = decl.End()
			continue
		}
		decl, ok := decl.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR || pos < decl.Lparen {
			return nil
		}
		if decl.Pos() < pos {
			prev = max(decl.Pos(), decl.Lparen)
		}
		for _, spec := range decl.Specs {
			if pos < spec.Pos() {
				if line(prev) == line(pos) {
					return nil // not on its own line
				}
				return spec.(*ast.ValueSpec)
			}
			if pos < spec.End() {
				return nil
			}
			prev = spec.End()
		}
		return nil
	}
	return nil
}

// embedPattern represents a valid //go:embed pattern.
// See: https://pkg.go.dev/embed#hdr-Directives
type embedPattern struct {
	pattern       string // glob pattern without "all:" prefix
	includeHidden bool   // true if "all:" prefix was present
}

// newEmbedPattern parses and validates a //go:embed pattern.
// The "all:" prefix (if present) is stripped and reflected in includeHidden.
// Returns an error if the pattern syntax is invalid.
func newEmbedPattern(s string) (embedPattern, error) {
	ep := embedPattern{pattern: s}
	if strings.HasPrefix(s, "all:") {
		ep.pattern = s[4:]
		ep.includeHidden = true
	}
	if _, err := path.Match(ep.pattern, ""); err != nil {
		return embedPattern{}, err
	}
	return ep, nil
}

// Match returns true if (and only if) the pattern matches the given filename.
// The pattern could also match a parent directory of name, in which case hidden
// files do not match (unless includeHidden is true).
func (ep embedPattern) Match(name string) bool {
	pattern := ep.pattern
	includeHidden := ep.includeHidden

	// Match this file.
	if matched, _ := path.Match(pattern, name); matched {
		return true
	}

	// Match parent directories.
	dir := name
	for {
		dir, _ = path.Split(dir)
		if dir == "" {
			return false
		}
		dir = path.Clean(dir)
		if matched, _ := path.Match(pattern, dir); matched {
			// Pattern matches the directory.
			if !includeHidden {
				suffix := name[len(dir):]
				if strings.Contains(suffix, "/_") || strings.Contains(suffix, "/.") {
					// Pattern matches a hidden file.
					// Hidden files are included when listed directly as a
					// pattern, or when the "all:" prefix is used, but not
					// when they are part of a directory tree without "all:".
					// Source:
					// > If a pattern names a directory, all files in the
					// > subtree rooted at that directory are embedded
					// > (recursively), except that files with names beginning
					// > with ‘.’ or ‘_’ are excluded.
					return false
				}
			}
			return true
		}
	}
}

// parseGoEmbed is like strings.Fields but for a //go:embed line. It parses
// regular fields and quoted fields (that may contain spaces). The position of
// args is pos.
func (p *Package) parseGoEmbed(args string, pos token.Pos) iter.Seq2[embedPattern, error] {
	return func(yield func(embedPattern, error) bool) {
		initialLen := len(args)
		for args != "" {
			patternPos := pos + token.Pos(initialLen-len(args))
			var pattern string
			switch args[0] {
			case '`', '"', '\\':
				// Parse the next pattern using the Go scanner.
				// This is perhaps a bit overkill, but it does correctly implement
				// parsing of the various Go strings.
				var sc scanner.Scanner
				fset := &token.FileSet{}
				file := fset.AddFile("", 0, len(args))
				sc.Init(file, []byte(args), nil, 0)
				_, tok, lit := sc.Scan()
				if tok != token.STRING || sc.ErrorCount != 0 {
					// Calculate start of token
					yield(embedPattern{}, types.Error{
						Fset: p.program.fset,
						Pos:  patternPos,
						Msg:  "invalid quoted string in //go:embed",
					})
					return
				}
				pattern = constant.StringVal(constant.MakeFromLiteral(lit, tok, 0))
				args = strings.TrimLeftFunc(args[len(lit):], unicode.IsSpace)
			default:
				// The value is just a regular value.
				// Split it at the first white space.
				index := strings.IndexFunc(args, unicode.IsSpace)
				if index < 0 {
					index = len(args)
				}
				pattern = args[:index]
				args = strings.TrimLeftFunc(args[len(pattern):], unicode.IsSpace)
			}
			ep, err := newEmbedPattern(pattern)
			if err != nil {
				yield(embedPattern{}, types.Error{
					Fset: p.program.fset,
					Pos:  patternPos,
					Msg:  "invalid pattern syntax",
				})
				return
			}
			if !yield(ep, nil) {
				return
			}
		}
	}
}

// isValidEmbedType returns whether the given Go type can be used as a
// //go:embed type. This is only true for embed.FS, strings, and byte slices.
// The second return value indicates that this is a byte slice, and therefore
// the contents of the file needs to be passed to the compiler.
func isValidEmbedType(typ types.Type) (valid, byteSlice bool) {
	if typ.Underlying() == types.Typ[types.String] {
		// string type
		return true, false
	}
	if sliceType, ok := typ.Underlying().(*types.Slice); ok {
		if elemType, ok := sliceType.Elem().Underlying().(*types.Basic); ok && elemType.Kind() == types.Byte {
			// byte slice type
			return true, true
		}
	}
	if namedType, ok := types.Unalias(typ).(*types.Named); ok && namedType.String() == "embed.FS" {
		// embed.FS type
		return true, false
	}
	return false, false
}

// Import implements types.Importer. It loads and parses packages it encounters
// along the way, if needed.
func (p *Package) Import(to string) (*types.Package, error) {
	if to == "unsafe" {
		return types.Unsafe, nil
	}
	to = p.resolveImportPath(to)
	if imported, ok := p.program.Packages[to]; ok {
		return imported.Pkg, nil
	} else {
		return nil, errors.New("package not imported: " + to)
	}
}

func (p *Package) resolveImportPath(to string) string {
	newTo, ok := p.ImportMap[to]
	if !ok {
		return to
	}
	if !p.program.analysis && strings.HasSuffix(newTo, ".test]") {
		if base, _, ok := strings.Cut(newTo, " ["); ok {
			return base
		}
	}
	return newTo
}
