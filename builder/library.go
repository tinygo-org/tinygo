package builder

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"tinygo.org/x/go-llvm"
)

// Library is a container for information about a single C library, such as a
// compiler runtime or libc.
type Library struct {
	// The library name, such as compiler-rt or picolibc.
	name string

	// makeHeaders creates a header include dir for the library
	makeHeaders func(target, includeDir string) error

	// cflags returns the C flags specific to this library
	cflags func(target, headerPath string) []string

	// cflagsForFile returns additional C flags for a particular source file.
	cflagsForFile func(path string) []string

	// needsLibc is set to true if this library needs libc headers.
	needsLibc bool

	// The source directory.
	sourceDir func() string

	// The input directory that contains headers and other non-source inputs.
	inputDir func() string

	// The directories in inputDir to hash, or nil to hash all of inputDir.
	inputSubdirs []string

	// The source files, relative to sourceDir.
	librarySources func(target string, libcNeedsMalloc bool) ([]string, error)

	// The source code for the crt1.o file, relative to sourceDir.
	crt1Source string
}

const (
	libraryHeaderPathPlaceholder  = "\x00HEADER\x00"
	libraryBuildDirPlaceholder    = "\x00BUILDDIR\x00"
	libraryCacheDirPlaceholder    = "\x00GOCACHE\x00"
	libraryTinyGoRootPlaceholder  = "\x00TINYGOROOT\x00"
	librarySourceDirPlaceholder   = "\x00SRCDIR\x00"
	libraryInputDirPlaceholder    = "\x00INPUTDIR\x00"
	libraryResourceDirPlaceholder = "\x00RESOURCEDIR\x00"
	// Increment when the archive construction changes in a way that can affect linking.
	libraryArchiveFormatVersion = 1
)

type librarySourceInput struct {
	Path      string
	Hash      string
	CFlags    []string
	rawCFlags []string
}

func (s librarySourceInput) cflags() []string {
	if s.rawCFlags != nil {
		return s.rawCFlags
	}
	return s.CFlags
}

type libraryCacheInput struct {
	Name             string
	Target           string
	LibcNeedsMalloc  bool
	ArchiveFormat    int
	CompilerBuildID  string
	LLVMVersion      string
	CompilerIdentity string
	ResourceDir      string
	SourceDir        string
	InputDir         string
	InputFiles       map[string]string
	ImplicitIncludes []string
	CompileInputs    map[string]map[string]string
	SystemHeaders    map[string]string `json:",omitempty"`
	GeneratedHeaders map[string]string
	CompileArgs      []string
	Sources          []librarySourceInput
	Crt1Source       string
	Crt1Hash         string

	rawSourceDir   string
	rawResourceDir string
	rawCompileArgs []string
}

type configuredLibrarySet struct {
	libc   *Library
	linker []*Library
}

func configuredLibc(config *compileopts.Config) (*Library, error) {
	switch config.Target.Libc {
	case "musl":
		return &libMusl, nil
	case "picolibc":
		return &libPicolibc, nil
	case "wasi-libc":
		switch config.WasiLibcName() {
		case "wasi-libc-wasip2":
			return &libWasiLibcWasip2, nil
		case "wasi-libc-wasip3":
			return &libWasiLibcWasip3, nil
		}
		return &libWasiLibc, nil
	case "wasmbuiltins":
		return &libWasmBuiltins, nil
	case "mingw-w64":
		return &libMinGW, nil
	case "darwin-libSystem", "glibc", "":
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown libc: %s", config.Target.Libc)
	}
}

func configuredLibraries(config *compileopts.Config) (configuredLibrarySet, error) {
	libc, err := configuredLibc(config)
	if err != nil {
		return configuredLibrarySet{}, err
	}
	if libc == &libWasiLibcWasip2 && llvm.VersionMajor < 22 {
		return configuredLibrarySet{}, fmt.Errorf("target wasip2 requires clang 22 or newer, but TinyGo uses LLVM %s", llvm.Version)
	}
	if libc == &libWasiLibcWasip3 && llvm.VersionMajor < 23 {
		return configuredLibrarySet{}, fmt.Errorf("target wasip3 requires clang 23 or newer, but TinyGo uses LLVM %s", llvm.Version)
	}
	libraries := configuredLibrarySet{libc: libc}
	if config.Target.RTLib == "compiler-rt" {
		libraries.linker = append(libraries.linker, &libCompilerRT)
	}
	if config.GC() == "boehm" {
		libraries.linker = append(libraries.linker, &BoehmGC)
	}
	return libraries, nil
}

func (libraries configuredLibrarySet) all() []*Library {
	result := make([]*Library, 0, 1+len(libraries.linker))
	if libraries.libc != nil {
		result = append(result, libraries.libc)
	}
	result = append(result, libraries.linker...)
	return result
}

func makeLibraryCacheInputs(config *compileopts.Config, libraries configuredLibrarySet) (map[string]*libraryCacheInput, map[string]string, error) {
	inputs := make(map[string]*libraryCacheInput)
	keys := make(map[string]string)
	keyConfig := *config
	keyConfig.LibraryKeys = keys

	setKey := func(l *Library) error {
		if _, ok := keys[l.name]; ok {
			return nil
		}
		input, err := l.cacheInput(&keyConfig)
		if err != nil {
			return err
		}
		inputs[l.name] = input
		keys[l.name] = input.key()
		return nil
	}

	for _, library := range libraries.all() {
		if err := setKey(library); err != nil {
			return nil, nil, err
		}
	}
	return inputs, keys, nil
}

func (input *libraryCacheInput) sourceDir() string {
	if input.rawSourceDir != "" {
		return input.rawSourceDir
	}
	return input.SourceDir
}

func (input *libraryCacheInput) resourceDir() string {
	if input.rawResourceDir != "" {
		return input.rawResourceDir
	}
	return input.ResourceDir
}

func (input *libraryCacheInput) compileArgs() []string {
	if input.rawCompileArgs != nil {
		return input.rawCompileArgs
	}
	return input.CompileArgs
}

func (l *Library) cacheInput(config *compileopts.Config) (*libraryCacheInput, error) {
	target := config.Triple()
	sourceDir := l.sourceDir()
	sources, err := l.librarySources(target, config.LibcNeedsMalloc())
	if err != nil {
		return nil, err
	}

	inputDir := sourceDir
	if l.inputDir != nil {
		inputDir = l.inputDir()
	}
	compilerBuildID, err := ReadBuildID()
	if err != nil {
		return nil, err
	}
	compilerID, err := clangCompilerIdentity()
	if err != nil {
		return nil, err
	}
	resourceDir := goenv.ClangResourceDir(config.TrimPath())
	if resourceDir == "" && !hasBuiltinTools {
		resourceDir, err = clangCompilerResourceDirectory()
		if err != nil {
			return nil, err
		}
	}
	compileArgs := l.compileArgs(config, target, libraryHeaderPathPlaceholder, libraryBuildDirPlaceholder, resourceDir)

	var replacements [][2]string
	if config.TrimPath() {
		replacements = buildLibraryPathReplacements(sourceDir, inputDir, resourceDir)
	}
	normPath := func(p string) string {
		if !config.TrimPath() {
			return p
		}
		return normalizeLibraryKeyPath(p, replacements)
	}

	keyCompileArgs := compileArgs
	if config.TrimPath() {
		keyCompileArgs = make([]string, len(compileArgs))
		for i, arg := range compileArgs {
			keyCompileArgs[i] = normalizeLibraryKeyArg(arg, replacements)
		}
	}

	input := libraryCacheInput{
		Name:             l.name,
		Target:           target,
		LibcNeedsMalloc:  config.LibcNeedsMalloc(),
		ArchiveFormat:    libraryArchiveFormatVersion,
		CompilerBuildID:  string(compilerBuildID),
		LLVMVersion:      llvm.Version,
		CompilerIdentity: compilerID,
		ResourceDir:      normPath(resourceDir),
		SourceDir:        normPath(sourceDir),
		InputDir:         normPath(inputDir),
		CompileArgs:      keyCompileArgs,
		Sources:          make([]librarySourceInput, 0, len(sources)),
		Crt1Source:       l.crt1Source,
		rawSourceDir:     sourceDir,
		rawResourceDir:   resourceDir,
		rawCompileArgs:   compileArgs,
	}
	rawSourceCFlags := make([][]string, len(sources))
	for i, source := range sources {
		hash, err := hashFile(filepath.Join(sourceDir, source))
		if err != nil {
			return nil, err
		}
		sourceInput := librarySourceInput{
			Path: filepath.ToSlash(source),
			Hash: hash,
		}
		if l.cflagsForFile != nil {
			cflags := l.cflagsForFile(source)
			rawSourceCFlags[i] = cflags
			sourceInput.rawCFlags = cflags
			if config.TrimPath() && len(cflags) > 0 {
				normCFlags := make([]string, len(cflags))
				for j, arg := range cflags {
					normCFlags[j] = normalizeLibraryKeyArg(arg, replacements)
				}
				sourceInput.CFlags = normCFlags
			} else {
				sourceInput.CFlags = cflags
			}
		}
		input.Sources = append(input.Sources, sourceInput)
	}
	if l.crt1Source != "" {
		hash, err := hashFile(filepath.Join(sourceDir, l.crt1Source))
		if err != nil {
			return nil, err
		}
		input.Crt1Source = filepath.ToSlash(l.crt1Source)
		input.Crt1Hash = hash
	}

	generatedHeaders, err := l.hashGeneratedHeaders(target)
	if err != nil {
		return nil, err
	}
	input.GeneratedHeaders = generatedHeaders

	var coveredRoots []string
	if len(l.inputSubdirs) == 0 {
		coveredRoots = []string{sourceDir, inputDir}
	} else {
		for _, subdir := range l.inputSubdirs {
			coveredRoots = append(coveredRoots, filepath.Join(inputDir, filepath.FromSlash(subdir)))
		}
	}
	for name, key := range config.LibraryKeys {
		if key != "" {
			coveredRoots = append(coveredRoots, config.LibraryPath(name))
		}
	}
	inputFiles, err := hashLibraryInputFiles(inputDir, l.inputSubdirs...)
	if err != nil {
		return nil, err
	}
	input.InputFiles = inputFiles
	allCompileArgs := slices.Clone(compileArgs)
	for _, cflags := range rawSourceCFlags {
		allCompileArgs = append(allCompileArgs, cflags...)
	}
	compileInputs, err := hashLibraryCompileInputs(allCompileArgs, coveredRoots...)
	if err != nil {
		return nil, err
	}
	if config.TrimPath() {
		normalized := make(map[string]map[string]string, len(compileInputs))
		for p, h := range compileInputs {
			normalized[normPath(p)] = h
		}
		input.CompileInputs = normalized
	} else {
		input.CompileInputs = compileInputs
	}

	if l.needsLibc && config.Target.Libc == "glibc" {
		if config.Options.Semaphore != nil {
			sema := config.Options.Semaphore
			sema <- struct{}{}
			defer func() { <-sema }()
		}
		input.ImplicitIncludes, err = clangIncludePaths(expandLibraryCompileArgs(compileArgs, os.DevNull, os.DevNull))
		if err != nil {
			return nil, err
		}
		input.SystemHeaders, err = l.hashSystemHeaders(&input, coveredRoots, config.Options.PrintCommands)
		if err != nil {
			return nil, err
		}
	}

	return &input, nil
}

func buildLibraryPathReplacements(sourceDir, inputDir, resourceDir string) [][2]string {
	type entry struct {
		from string
		to   string
	}
	var entries []entry
	add := func(from, to string) {
		if from == "" {
			return
		}
		clean := filepath.Clean(from)
		entries = append(entries, entry{clean, to})
		if slash := filepath.ToSlash(clean); slash != clean {
			entries = append(entries, entry{slash, to})
		}
		if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != clean {
			entries = append(entries, entry{resolved, to})
			if slash := filepath.ToSlash(resolved); slash != resolved {
				entries = append(entries, entry{slash, to})
			}
		}
	}
	add(sourceDir, librarySourceDirPlaceholder)
	add(inputDir, libraryInputDirPlaceholder)
	add(resourceDir, libraryResourceDirPlaceholder)
	add(goenv.Get("TINYGOROOT"), libraryTinyGoRootPlaceholder)

	slices.SortFunc(entries, func(a, b entry) int {
		if len(a.from) != len(b.from) {
			return len(b.from) - len(a.from)
		}
		return strings.Compare(a.from, b.from)
	})

	replacements := make([][2]string, 0, len(entries))
	for _, e := range entries {
		replacements = append(replacements, [2]string{e.from, e.to})
	}
	return replacements
}

func normalizeLibraryKeyPath(p string, replacements [][2]string) string {
	if p == "" {
		return ""
	}
	for _, r := range replacements {
		if p == r[0] {
			return r[1]
		}
		if strings.HasPrefix(p, r[0]) && len(p) > len(r[0]) && (p[len(r[0])] == '/' || p[len(r[0])] == '\\') {
			return r[1] + filepath.ToSlash(p[len(r[0]):])
		}
	}
	return filepath.ToSlash(p)
}

func normalizeLibraryKeyArg(arg string, replacements [][2]string) string {
	for _, r := range replacements {
		if strings.Contains(arg, r[0]) {
			arg = strings.ReplaceAll(arg, r[0], r[1])
		}
	}
	return arg
}

func (l *Library) hashSystemHeaders(input *libraryCacheInput, coveredRoots []string, printCommands func(string, ...string)) (map[string]string, error) {
	dir, err := os.MkdirTemp("", "tinygo-lib-deps-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	headerDir := filepath.Join(dir, "include")
	if l.makeHeaders != nil {
		if err := os.MkdirAll(headerDir, 0o777); err != nil {
			return nil, err
		}
		if err := l.makeHeaders(input.Target, headerDir); err != nil {
			return nil, err
		}
	}
	roots := append(append([]string(nil), coveredRoots...), dir)
	resourceDir := input.rawResourceDir
	if resourceDir == "" {
		resourceDir = input.ResourceDir
	}
	if resourceDir != "" {
		roots = append(roots, appendPath(resourceDir, "include"))
	}
	args := expandLibraryCompileArgs(input.compileArgs(), headerDir, dir)
	sources := append([]librarySourceInput(nil), input.Sources...)
	if input.Crt1Source != "" {
		sources = append(sources, librarySourceInput{Path: input.Crt1Source})
	}
	hashes := make(map[string]string)
	for _, source := range sources {
		if strings.ToLower(filepath.Ext(source.Path)) == ".s" {
			continue
		}
		path := filepath.Join(input.sourceDir(), filepath.FromSlash(source.Path))
		flags := append(append([]string(nil), args...), source.cflags()...)
		flags = append(flags, "-o", os.DevNull, path)
		dependencies, err := scanCDependencies(path, dir, flags, printCommands)
		if err != nil {
			return nil, err
		}
		for _, dependency := range dependencies {
			if libraryInputCovered(dependency, roots) {
				continue
			}
			if _, ok := hashes[dependency]; ok {
				continue
			}
			hash, err := hashFile(dependency)
			if err != nil {
				return nil, err
			}
			hashes[dependency] = hash
		}
	}
	return hashes, nil
}

func (input *libraryCacheInput) key() string {
	data, err := json.Marshal(input)
	if err != nil {
		panic(err)
	}
	sum := sha512.Sum512_224(data)
	return hex.EncodeToString(sum[:])
}

func (l *Library) hashGeneratedHeaders(target string) (map[string]string, error) {
	if l.makeHeaders == nil {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "tinygo-lib-headers-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := l.makeHeaders(target, dir); err != nil {
		return nil, err
	}
	return hashLibraryInputFiles(dir)
}

func hashLibraryInputFiles(root string, subdirs ...string) (map[string]string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	hashes := map[string]string{}
	info, err := os.Stat(resolvedRoot)
	if err != nil {
		return nil, err
	}
	if info.Mode().IsRegular() {
		hash, err := hashFile(resolvedRoot)
		if err != nil {
			return nil, err
		}
		hashes["."] = hash
		return hashes, nil
	}
	if !info.IsDir() {
		return hashes, nil
	}
	if len(subdirs) == 0 {
		subdirs = []string{""}
	}
	for _, subdir := range subdirs {
		subpath := filepath.FromSlash(subdir)
		if err := hashLibraryInputDir(filepath.Join(resolvedRoot, subpath), subpath, hashes, make(map[string]bool)); err != nil {
			return nil, err
		}
	}
	return hashes, nil
}

func hashLibraryInputDir(dir, prefix string, hashes map[string]string, ancestors map[string]bool) error {
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	resolvedDir, err = filepath.Abs(resolvedDir)
	if err != nil {
		return err
	}
	if ancestors[resolvedDir] {
		return nil
	}
	ancestors[resolvedDir] = true
	defer delete(ancestors, resolvedDir)

	entries, err := os.ReadDir(resolvedDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(resolvedDir, entry.Name())
		rel := filepath.Join(prefix, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if filepath.IsAbs(target) {
				parent, suffix := target, ""
				for {
					resolved, err := filepath.EvalSymlinks(parent)
					if err == nil {
						target = filepath.Join(resolved, suffix)
						break
					}
					if !errors.Is(err, fs.ErrNotExist) {
						return err
					}
					if filepath.Dir(parent) == parent {
						break
					}
					suffix = filepath.Join(filepath.Base(parent), suffix)
					parent = filepath.Dir(parent)
				}
				if strings.EqualFold(filepath.VolumeName(resolvedDir), filepath.VolumeName(target)) {
					target, err = filepath.Rel(resolvedDir, target)
					if err != nil {
						return err
					}
				}
			}
			hashes["\x00symlink:"+filepath.ToSlash(rel)] = target
		}
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) && entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := hashLibraryInputDir(path, rel, hashes, ancestors); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		hash, err := hashFile(path)
		if err != nil {
			return err
		}
		hashes[filepath.ToSlash(rel)] = hash
	}
	return nil
}

func libraryInputCovered(path string, roots []string) bool {
	resolvedPath, err := filepath.EvalSymlinks(path)
	missing := err != nil
	if missing {
		// A keyed library may not have published its headers yet.
		if !errors.Is(err, fs.ErrNotExist) || filepath.Clean(path) != path {
			return false
		}
		resolvedPath = path
	}
	for _, root := range roots {
		resolvedRoot := root
		if !missing {
			var resolveErr error
			resolvedRoot, resolveErr = filepath.EvalSymlinks(root)
			if resolveErr != nil {
				continue
			}
		}
		rel, err := filepath.Rel(resolvedRoot, resolvedPath)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func hashLibraryCompileInputs(args []string, coveredRoots ...string) (map[string]map[string]string, error) {
	paths := compilerInputPaths(args)
	inputs := make(map[string]map[string]string, len(paths))
	for _, path := range paths {
		if strings.Contains(path, libraryHeaderPathPlaceholder) ||
			strings.Contains(path, libraryBuildDirPlaceholder) {
			continue
		}
		if libraryInputCovered(path, coveredRoots) {
			continue
		}
		_, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			inputs[path] = nil
			continue
		}
		if err != nil {
			return nil, err
		}
		hashes, err := hashLibraryInputFiles(path)
		if err != nil {
			return nil, err
		}
		inputs[path] = hashes
	}
	return inputs, nil
}

func compilerInputPaths(args []string) []string {
	var paths []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-I", "-isystem", "-iquote", "-idirafter", "-include", "-imacros",
			"-resource-dir", "--sysroot", "-isysroot":
			if i+1 < len(args) {
				i++
				path := args[i]
				if arg == "-resource-dir" {
					path = appendPath(path, "include")
				}
				paths = append(paths, path)
			}
		default:
			for _, prefix := range []string{
				"-I", "-isystem", "-iquote", "-idirafter", "-include", "-imacros",
				"-resource-dir=", "--sysroot=", "-isysroot",
			} {
				if strings.HasPrefix(arg, prefix) && len(arg) != len(prefix) {
					path := strings.TrimPrefix(arg, prefix)
					if prefix == "-resource-dir=" {
						path = appendPath(path, "include")
					}
					paths = append(paths, path)
					break
				}
			}
		}
	}
	return paths
}

func (l *Library) compileArgs(config *compileopts.Config, target, headerPath, dir, resourceDir string) []string {
	remapDir := filepath.Join(".tinygo-build", l.name)
	if config.TrimPath() {
		remapDir = config.CSourcePath(filepath.Join("github.com/tinygo-org/tinygo", ".tinygo-build", l.name))
	}
	debugPrefixMap := "-fdebug-prefix-map=" + dir + "=" + remapDir
	if config.TrimPath() {
		debugPrefixMap = compileopts.DebugPrefixMap(dir, remapDir)
	}
	args := append(l.cflags(target, headerPath), "-c", "-Oz", "-gdwarf-4", "-ffunction-sections", "-fdata-sections", "-Wno-macro-redefined", "--target="+compileopts.LLVMTriple(target), debugPrefixMap)
	if config.TrimPath() {
		args = append(args,
			compileopts.FilePrefixMap(goenv.Get("TINYGOROOT"), config.CSourcePath("github.com/tinygo-org/tinygo")),
			compileopts.FilePrefixMap(libraryCacheDirPlaceholder, config.CSourcePath("tinygo-cache")),
			"-gno-record-command-line",
		)
		if resourceDir != "" {
			args = append(args, compileopts.FilePrefixMap(resourceDir, config.CSourcePath("clang")))
		}
	}
	if resourceDir != "" {
		args = append(args, "-resource-dir="+resourceDir)
	}
	cpu := config.CPU()
	if cpu != "" {
		// X86 has deprecated the -mcpu flag, so we need to use -march instead.
		// However, ARM has not done this.
		if strings.HasPrefix(target, "i386") || strings.HasPrefix(target, "x86_64") {
			args = append(args, "-march="+cpu)
		} else if strings.HasPrefix(target, "avr") {
			args = append(args, "-mmcu="+cpu)
		} else {
			args = append(args, "-mcpu="+cpu)
		}
	}
	if config.ABI() != "" {
		args = append(args, "-mabi="+config.ABI())
	}
	if config.Target.Arch != "" {
		args = append(args, "-march="+config.Target.Arch)
	}
	if model := config.LibraryCodeModel(); model != "" {
		args = append(args, "-mcmodel="+model)
	}
	switch compileopts.CanonicalArchName(target) {
	case "arm":
		if strings.Split(target, "-")[2] == "linux" {
			args = append(args, "-fno-unwind-tables", "-fno-asynchronous-unwind-tables")
		} else {
			args = append(args, "-fshort-enums", "-fomit-frame-pointer", "-mfloat-abi=soft", "-fno-unwind-tables", "-fno-asynchronous-unwind-tables")
		}
	case "avr":
		// AVR defaults to C float and double both being 32-bit. This deviates
		// from what most code (and certainly compiler-rt) expects. So we need
		// to force the compiler to use 64-bit floating point numbers for
		// double.
		args = append(args, "-mdouble=64")
	case "riscv32":
		args = append(args, "-fforce-enable-int128")
	case "mips":
		args = append(args, "-fno-pic")
	}
	if config.Target.SoftFloat {
		// Use softfloat instead of floating point instructions. This is
		// supported on many architectures.
		args = append(args, "-msoft-float")
	} else {
		if strings.HasPrefix(target, "armv5") {
			// On ARMv5 we need to explicitly enable hardware floating point
			// instructions: Clang appears to assume the hardware doesn't have a
			// FPU otherwise.
			args = append(args, "-mfpu=vfpv2")
		}
	}
	if l.needsLibc {
		args = append(args, config.LibcCFlags()...)
		args = append(args, config.LibcHeaderPrefixMaps()...)
	}
	if config.TrimPath() && l.makeHeaders != nil {
		args = append(args, compileopts.FilePrefixMap(headerPath, config.CSourcePath("tinygo-cache/"+l.name+"/include")))
	}
	return appendCacheStableCFlags(args)
}

func expandLibraryCompileArgs(args []string, headerPath, dir string) []string {
	expanded := append([]string(nil), args...)
	for i, arg := range expanded {
		arg = strings.ReplaceAll(arg, libraryHeaderPathPlaceholder, headerPath)
		arg = strings.ReplaceAll(arg, libraryBuildDirPlaceholder, dir)
		arg = strings.ReplaceAll(arg, libraryCacheDirPlaceholder, goenv.Get("GOCACHE"))
		expanded[i] = arg
	}
	return expanded
}

// load returns a compile job to build this library file for the given target
// and CPU. It may return a dummy compileJob if the library build is already
// cached. The path is stored as job.result but is only valid after the job has
// been run.
// The provided tmpdir will be used to store intermediary files and possibly the
// output archive file, it is expected to be removed after use.
// As a side effect, this call creates the library header files if they didn't
// exist yet.
func (l *Library) load(config *compileopts.Config, tmpdir string, input *libraryCacheInput) (job *compileJob, abortLock func(), err error) {
	key := input.key()
	if existingKey, ok := config.LibraryKeys[l.name]; ok {
		if existingKey != key {
			return nil, nil, fmt.Errorf("library cache key changed for %s", l.name)
		}
	} else {
		return nil, nil, fmt.Errorf("library cache key missing for %s", l.name)
	}
	outdir := config.LibraryPath(l.name)
	archiveFilePath := filepath.Join(outdir, "lib.a")

	// Create a lock on the output (if supported).
	// This is a bit messy, but avoids a deadlock because it is ordered consistently with other library loads within a build.
	outname := filepath.Base(outdir)
	unlock := lock(filepath.Join(goenv.Get("GOCACHE"), outname+".lock"))
	var ok bool
	defer func() {
		if !ok {
			unlock()
		}
	}()

	// Try to fetch this library from the cache.
	if _, err := os.Stat(archiveFilePath); err == nil {
		return dummyCompileJob(archiveFilePath), func() {}, nil
	}
	// Cache miss, build it now.

	headerPath := filepath.Join(outdir, "include")
	if err := l.prepareHeaders(config.Triple(), outdir); err != nil {
		return nil, nil, err
	}

	dir := filepath.Join(tmpdir, "build-lib-"+l.name)
	err = os.Mkdir(dir, 0777)
	if err != nil {
		return nil, nil, err
	}

	// Precalculate the flags to the compiler invocation.
	// Note: -fdebug-prefix-map is necessary to make the output archive
	// reproducible. Otherwise the temporary directory is stored in the archive
	// itself, which varies each run.
	args := expandLibraryCompileArgs(input.compileArgs(), headerPath, dir)

	var once sync.Once

	// Create job to put all the object files in a single archive. This archive
	// file is the (static) library file.
	var objs []string
	job = &compileJob{
		description: "ar " + l.name + "/lib.a",
		result:      filepath.Join(goenv.Get("GOCACHE"), outname, "lib.a"),
		run: func(*compileJob) error {
			defer once.Do(unlock)

			// Create an archive of all object files.
			f, err := os.CreateTemp(outdir, "libc.a.tmp*")
			if err != nil {
				return err
			}
			tmpName := f.Name()
			err = makeArchive(f, objs)
			if err != nil {
				f.Close()
				os.Remove(tmpName)
				return err
			}
			err = f.Close()
			if err != nil {
				os.Remove(tmpName)
				return err
			}
			err = os.Chmod(tmpName, 0o644) // TempFile uses 0o600 by default
			if err != nil {
				os.Remove(tmpName)
				return err
			}
			// Store this archive in the cache.
			return robustRename(tmpName, archiveFilePath)
		},
	}

	sourceDir := input.sourceDir()

	// Create jobs to compile all sources. These jobs are depended upon by the
	// archive job above, so must be run first.
	type sourceGroup struct {
		flags []string   // extra flags for these files
		files [][]string // -o, object path, source path
	}
	var groups []sourceGroup
	groupSize := compileGroupSize(len(input.Sources), cap(config.Options.Semaphore))
	for _, source := range input.Sources {
		// Strip leading "../" parts off the path.
		cleanpath := source.Path
		for strings.HasPrefix(cleanpath, "../") {
			cleanpath = cleanpath[3:]
		}
		srcpath := filepath.Join(sourceDir, filepath.FromSlash(source.Path))
		objpath := filepath.Join(dir, filepath.FromSlash(cleanpath)+".o")
		os.MkdirAll(filepath.Dir(objpath), 0o777)
		objs = append(objs, objpath)

		flags := source.cflags()
		if n := len(groups); n == 0 || len(groups[n-1].files) == groupSize || !slices.Equal(groups[n-1].flags, flags) {
			groups = append(groups, sourceGroup{flags: flags})
		}
		group := &groups[len(groups)-1]
		group.files = append(group.files, []string{"-o", objpath, srcpath})
	}
	for _, group := range groups {
		name := group.files[0][2]
		if len(group.files) > 1 {
			name = l.name
		}
		job.dependencies = append(job.dependencies, &compileJob{
			description: "compile " + name,
			run: func(*compileJob) error {
				compileArgs := slices.Concat(args, group.flags)
				if config.Options.PrintCommands != nil {
					for _, file := range group.files {
						config.Options.PrintCommands("clang", slices.Concat(compileArgs, file)...)
					}
				}
				err := runCCompiler(append(compileArgs, slices.Concat(group.files...)...)...)
				if err != nil {
					return &commandError{"failed to build", name, err}
				}
				return nil
			},
		})
	}

	// Create crt1.o job, if needed.
	// Add this as a (fake) dependency to the ar file so it gets compiled.
	// (It could be done in parallel with creating the ar file, but it probably
	// won't make much of a difference in speed).
	if l.crt1Source != "" {
		srcpath := filepath.Join(sourceDir, l.crt1Source)
		crt1Job := &compileJob{
			description: "compile " + srcpath,
			run: func(*compileJob) error {
				var compileArgs []string
				compileArgs = append(compileArgs, args...)
				tmpfile, err := os.CreateTemp(outdir, "crt1.o.tmp*")
				if err != nil {
					return err
				}
				tmpName := tmpfile.Name()
				tmpfile.Close()
				compileArgs = append(compileArgs, "-o", tmpName, srcpath)
				if config.Options.PrintCommands != nil {
					config.Options.PrintCommands("clang", compileArgs...)
				}
				err = runCCompiler(compileArgs...)
				if err != nil {
					os.Remove(tmpName)
					return &commandError{"failed to build", srcpath, err}
				}
				return os.Rename(tmpName, filepath.Join(outdir, "crt1.o"))
			},
		}
		job.dependencies = append(job.dependencies, crt1Job)
	}

	ok = true
	return job, func() {
		once.Do(unlock)
	}, nil
}

// compileGroupSize returns how many C files one clang process compiles. Small
// libraries use small groups, so that all processors have work.
func compileGroupSize(files, parallelism int) int {
	if !hasBuiltinTools {
		return 1 // other clang binaries accept only one -o flag
	}
	return min(max(files/(4*max(parallelism, 1)), 1), 16)
}

func (l *Library) prepareHeaders(target, outdir string) error {
	if err := os.MkdirAll(outdir, 0o777); err != nil {
		return err
	}
	if l.makeHeaders == nil {
		return nil
	}
	headerPath := filepath.Join(outdir, "include")
	if _, err := os.Stat(headerPath); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	temporaryHeaderPath, err := os.MkdirTemp(outdir, "include.tmp*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporaryHeaderPath)
	if err := l.makeHeaders(target, temporaryHeaderPath); err != nil {
		return err
	}
	if err := os.Chmod(temporaryHeaderPath, 0o755); err != nil {
		return err
	}
	if err := os.Rename(temporaryHeaderPath, headerPath); err != nil {
		switch {
		case errors.Is(err, fs.ErrExist):
		case runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission):
			if _, statErr := os.Stat(headerPath); statErr != nil {
				return err
			}
		default:
			return err
		}
	}
	return nil
}
