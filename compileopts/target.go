package compileopts

// This file loads a target specification from a JSON file.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"unicode"

	"github.com/tinygo-org/tinygo/goenv"
	"tinygo.org/x/go-llvm"
)

// Target specification for a given target. Used for bare metal targets.
//
// The target specification is mostly inspired by Rust:
// https://doc.rust-lang.org/nightly/nightly-rustc/rustc_target/spec/struct.TargetOptions.html
// https://github.com/shepmaster/rust-arduino-blink-led-no-core-with-cargo/blob/master/blink/arduino.json
type TargetSpec struct {
	Inherits         []string `json:"inherits,omitempty"`
	InheritableOnly  bool     `json:"inheritable-only"` // this target is only meant to be inherited from, not used directly
	Triple           string   `json:"llvm-target,omitempty"`
	CPU              string   `json:"cpu,omitempty"`
	ABI              string   `json:"target-abi,omitempty"` // roughly equivalent to -mabi= flag
	Arch             string   `json:"arch,omitempty"`       // -march= flag for C code
	Features         string   `json:"features,omitempty"`
	GOOS             string   `json:"goos,omitempty"`
	GOARCH           string   `json:"goarch,omitempty"`
	SoftFloat        bool     // used for non-baremetal systems (GOMIPS=softfloat etc)
	BuildTags        []string `json:"build-tags,omitempty"`
	BuildMode        string   `json:"buildmode,omitempty"` // default build mode (if nothing specified)
	Opt              string   `json:"opt,omitempty"`       // default optimization level: 0, 1, 2, s or z
	GC               string   `json:"gc,omitempty"`
	PanicUnwind      string   `json:"panic-unwind,omitempty"`
	Scheduler        string   `json:"scheduler,omitempty"`
	Serial           string   `json:"serial,omitempty"` // which serial output to use (uart, usb, none)
	Linker           string   `json:"linker,omitempty"`
	LinkerFlavor     string   `json:"linker-flavor,omitempty"` // how to drive the configured linker (for example: gnu, coff, darwin)
	RTLib            string   `json:"rtlib,omitempty"`         // compiler runtime library (libgcc, compiler-rt)
	Libc             string   `json:"libc,omitempty"`
	AutoStackSize    *bool    `json:"automatic-stack-size,omitempty"` // Determine stack size automatically at compile time.
	DefaultStackSize uint64   `json:"default-stack-size,omitempty"`   // Default stack size if the size couldn't be determined at compile time.
	CFlags           []string `json:"cflags,omitempty"`
	LDFlags          []string `json:"ldflags,omitempty"`
	LinkerScript     string   `json:"linkerscript,omitempty"`
	ExtraFiles       []string `json:"extra-files,omitempty"`
	RP2040BootPatch  *bool    `json:"rp2040-boot-patch,omitempty"` // Patch RP2040 2nd stage bootloader checksum
	BootPatches      []string `json:"boot-patches,omitempty"`      // Bootloader patches to be applied in the order they appear.
	Emulator         string   `json:"emulator,omitempty"`
	FlashCommand     string   `json:"flash-command,omitempty"`
	GDB              []string `json:"gdb,omitempty"`
	PortReset        string   `json:"flash-1200-bps-reset,omitempty"`
	SerialPort       []string `json:"serial-port,omitempty"` // serial port IDs in the form "vid:pid"
	FlashMethod      string   `json:"flash-method,omitempty"`
	FlashVolume      []string `json:"msd-volume-name,omitempty"`
	FlashFilename    string   `json:"msd-firmware-name,omitempty"`
	FirmwareExts     []string `json:"firmware-extensions,omitempty"`
	UF2FamilyID      string   `json:"uf2-family-id,omitempty"`
	BinaryFormat     string   `json:"binary-format,omitempty"`
	OpenOCDInterface string   `json:"openocd-interface,omitempty"`
	OpenOCDTarget    string   `json:"openocd-target,omitempty"`
	OpenOCDTransport string   `json:"openocd-transport,omitempty"`
	OpenOCDCommands  []string `json:"openocd-commands,omitempty"`
	OpenOCDVerify    *bool    `json:"openocd-verify,omitempty"` // enable verify when flashing with openocd
	JLinkDevice      string   `json:"jlink-device,omitempty"`
	ADBPreCommands   []string `json:"adb-pre-commands,omitempty"`
	ADBPushRemote    string   `json:"adb-push-remote,omitempty"`
	ADBPostCommands  []string `json:"adb-post-commands,omitempty"`
	ProbeRSChip      string   `json:"probe-rs-chip,omitempty"`
	CodeModel        string   `json:"code-model,omitempty"`
	RelocationModel  string   `json:"relocation-model,omitempty"`
	WITPackage       string   `json:"wit-package,omitempty"`
	WITWorld         string   `json:"wit-world,omitempty"`
	// IntGlobals sets package level int variables, by package path and then
	// name. A child target overrides the keys it sets and inherits the others.
	IntGlobals       map[string]map[string]uint64 `json:"int-globals,omitempty"`
	BoardPackage     string                       `json:"boardpackage,omitempty"`
	LinkerSearchDirs []string                     `json:"-"`
	TargetDir        string                       `json:"-"`
}

// overrideProperties overrides all properties that are set in child into itself using reflection.
func (spec *TargetSpec) overrideProperties(child *TargetSpec) error {
	specType := reflect.TypeOf(spec).Elem()
	specValue := reflect.ValueOf(spec).Elem()
	childValue := reflect.ValueOf(child).Elem()

	for i := 0; i < specType.NumField(); i++ {
		field := specType.Field(i)
		if field.Tag.Get("json") == "-" {
			continue
		}
		src := childValue.Field(i)
		dst := specValue.Field(i)

		switch kind := field.Type.Kind(); kind {
		case reflect.String: // for strings, just copy the field of child to spec if not empty
			if src.Len() > 0 {
				dst.Set(src)
			}
		case reflect.Uint, reflect.Uint32, reflect.Uint64: // for Uint, copy if not zero
			if src.Uint() != 0 {
				dst.Set(src)
			}
		case reflect.Bool:
			if src.Bool() {
				dst.Set(src)
			}
		case reflect.Map: // for maps, merge keys and let the child win
			if src.Len() > 0 {
				dst.Set(mergeMaps(dst, src))
			}
		case reflect.Pointer: // for pointers, copy if not nil
			if !src.IsNil() {
				dst.Set(src)
			}
		case reflect.Slice: // for slices, append the field and check for duplicates
			dst.Set(reflect.AppendSlice(dst, src))
			for i := 0; i < dst.Len(); i++ {
				v := dst.Index(i).String()
				for j := i + 1; j < dst.Len(); j++ {
					w := dst.Index(j).String()
					if v == w {
						return fmt.Errorf("duplicate value '%s' in field %s", v, field.Name)
					}
				}
			}
		default:
			return fmt.Errorf("unknown field type: %s", kind)
		}
	}
	return nil
}

// mergeMaps returns a new map with the entries of dst and src. Entries of src
// win, except that nested maps are merged.
func mergeMaps(dst, src reflect.Value) reflect.Value {
	merged := reflect.MakeMap(src.Type())
	iter := dst.MapRange()
	for iter.Next() {
		merged.SetMapIndex(iter.Key(), iter.Value())
	}
	iter = src.MapRange()
	for iter.Next() {
		v := iter.Value()
		if old := merged.MapIndex(iter.Key()); v.Kind() == reflect.Map && old.IsValid() {
			v = mergeMaps(old, v)
		}
		merged.SetMapIndex(iter.Key(), v)
	}
	return merged
}

// load reads a target specification from the JSON in the given io.Reader. It
// may load more targets specified using the "inherits" property.
func (spec *TargetSpec) load(r io.Reader) error {
	err := json.NewDecoder(r).Decode(spec)
	if err != nil {
		return err
	}

	return nil
}

type goModule struct {
	Path    string        `json:"Path"`
	Version string        `json:"Version"`
	Dir     string        `json:"Dir"`
	Error   *goModuleErr  `json:"Error"`
	Replace *goModule     `json:"Replace"`
}

type goModuleErr struct {
	Err string `json:"Err"`
}

type targetLoader struct {
	workDir    string
	rootDir    string
	targetsDir string
	modules    []goModule
	modulesErr error
	loadedMods bool
	visiting   map[string]bool
}

func newTargetLoader(options *Options) (*targetLoader, error) {
	workDir := options.Directory
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	rootDir := canonicalPath(goenv.Get("TINYGOROOT"))
	targetsDir := canonicalPath(filepath.Join(rootDir, "targets"))
	return &targetLoader{
		workDir:    workDir,
		rootDir:    rootDir,
		targetsDir: targetsDir,
		visiting:   make(map[string]bool),
	}, nil
}

func canonicalPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(resolved)
}

func isInsideDir(targetPath, baseDir string) bool {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func parsePkgTarget(str string) (importPath, fileName string, err error) {
	body := strings.TrimPrefix(str, "pkg:")
	if body == "" {
		return "", "", fmt.Errorf("invalid pkg target %q: empty package path", str)
	}
	if strings.Contains(body, `\`) {
		return "", "", fmt.Errorf("invalid pkg target %q: backslashes are not allowed", str)
	}
	if strings.IndexFunc(body, unicode.IsSpace) >= 0 {
		return "", "", fmt.Errorf("invalid pkg target %q: whitespace is not allowed", str)
	}
	if strings.Contains(body, "@") {
		return "", "", fmt.Errorf("invalid pkg target %q: version suffixes are not allowed", str)
	}
	if strings.HasPrefix(body, "/") || strings.HasSuffix(body, "/") {
		return "", "", fmt.Errorf("invalid pkg target %q: leading or trailing slash is not allowed", str)
	}
	segments := strings.Split(body, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", "", fmt.Errorf("invalid pkg target %q: invalid path segment %q", str, seg)
		}
	}
	if strings.HasSuffix(body, ".json") {
		idx := strings.LastIndex(body, "/")
		if idx < 0 {
			return "", "", fmt.Errorf("invalid pkg target %q: missing package path before json file", str)
		}
		importPath = body[:idx]
		fileName = body[idx+1:]
		if fileName == ".json" {
			return "", "", fmt.Errorf("invalid pkg target %q: empty json filename", str)
		}
		return importPath, fileName, nil
	}
	return body, "target.json", nil
}

func (l *targetLoader) ensureModules() ([]goModule, error) {
	if l.loadedMods {
		return l.modules, l.modulesErr
	}
	l.loadedMods = true

	cmd := exec.Command("go", "list", "-m", "-json", "all")
	cmd.Dir = l.workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			l.modulesErr = fmt.Errorf("go list -m -json all in %s failed: %w: %s", l.workDir, err, msg)
		} else {
			l.modulesErr = fmt.Errorf("go list -m -json all in %s failed: %w", l.workDir, err)
		}
		return nil, l.modulesErr
	}

	dec := json.NewDecoder(&stdout)
	for {
		var mod goModule
		if err := dec.Decode(&mod); err != nil {
			if err == io.EOF {
				break
			}
			l.modulesErr = fmt.Errorf("failed to parse go list -m output in %s: %w", l.workDir, err)
			return nil, l.modulesErr
		}
		l.modules = append(l.modules, mod)
	}
	return l.modules, nil
}

func (l *targetLoader) resolvePkgDir(importPath string) (string, error) {
	modules, err := l.ensureModules()
	if err != nil {
		return "", fmt.Errorf("resolving %s (in %s): %w", importPath, l.workDir, err)
	}

	var best *goModule
	for i := range modules {
		m := &modules[i]
		if importPath == m.Path || strings.HasPrefix(importPath, m.Path+"/") {
			if best == nil || len(m.Path) > len(best.Path) {
				best = m
			}
		}
	}
	if best == nil {
		return "", fmt.Errorf("package %q: module not found in %s", importPath, l.workDir)
	}
	if best.Error != nil {
		return "", fmt.Errorf("package %q: %s", importPath, best.Error.Err)
	}
	if best.Replace != nil && best.Replace.Error != nil {
		return "", fmt.Errorf("package %q: %s", importPath, best.Replace.Error.Err)
	}
	modDir := best.Dir
	if modDir == "" && best.Replace != nil {
		modDir = best.Replace.Dir
	}
	if modDir == "" {
		dlMod := best
		if best.Replace != nil {
			dlMod = best.Replace
		}
		var dlErr error
		modDir, dlErr = l.downloadModule(dlMod)
		if dlErr != nil {
			return "", fmt.Errorf("package %q: module %s has no local directory (%w)", importPath, best.Path, dlErr)
		}
	}
	if modDir == "" {
		return "", fmt.Errorf("package %q: module %s has no local directory (not downloaded)", importPath, best.Path)
	}

	subpath := strings.TrimPrefix(importPath, best.Path)
	subpath = strings.TrimPrefix(subpath, "/")
	pkgDir := modDir
	if subpath != "" {
		pkgDir = filepath.Join(modDir, filepath.FromSlash(subpath))
	}
	if info, err := os.Stat(pkgDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("package %q: directory %s does not exist", importPath, pkgDir)
	}
	return pkgDir, nil
}

func (l *targetLoader) downloadModule(mod *goModule) (string, error) {
	spec := mod.Path
	if mod.Version != "" {
		spec += "@" + mod.Version
	}
	cmd := exec.Command("go", "mod", "download", "-json", spec)
	cmd.Dir = l.workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("go mod download %s failed: %w: %s", spec, err, msg)
		}
		return "", fmt.Errorf("go mod download %s failed: %w", spec, err)
	}
	var dl struct {
		Dir   string `json:"Dir"`
		Error string `json:"Error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &dl); err != nil {
		return "", fmt.Errorf("failed to parse go mod download output for %s: %w", spec, err)
	}
	if dl.Error != "" {
		return "", fmt.Errorf("go mod download %s: %s", spec, dl.Error)
	}
	if dl.Dir != "" {
		mod.Dir = dl.Dir
	}
	return dl.Dir, nil
}

// ResolvePackageDir resolves a Go package import path to its local directory
// using the Go module graph rooted at workDir (or the current directory if empty).
func ResolvePackageDir(workDir, importPath string) (string, error) {
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	l := &targetLoader{workDir: workDir}
	return l.resolvePkgDir(importPath)
}

func (l *targetLoader) resolvePkgTarget(str string) (string, error) {
	importPath, fileName, err := parsePkgTarget(str)
	if err != nil {
		return "", err
	}
	pkgDir, err := l.resolvePkgDir(importPath)
	if err != nil {
		return "", fmt.Errorf("target %q: %w", str, err)
	}
	targetFile := filepath.Join(pkgDir, fileName)
	if !fileExists(targetFile) {
		return "", fmt.Errorf("target %q: target file %s does not exist", str, targetFile)
	}
	return canonicalPath(targetFile), nil
}

func (l *targetLoader) resolveTargetPath(str, baseDir string) (string, error) {
	if strings.HasPrefix(str, "pkg:") {
		return l.resolvePkgTarget(str)
	}
	if strings.HasSuffix(str, ".json") {
		if filepath.IsAbs(str) {
			if !fileExists(str) {
				return "", fmt.Errorf("target file %s does not exist", str)
			}
			return canonicalPath(str), nil
		}
		if baseDir != "" {
			cand := filepath.Join(baseDir, str)
			if fileExists(cand) {
				return canonicalPath(cand), nil
			}
			fallback := filepath.Join(l.rootDir, str)
			if fileExists(fallback) {
				return canonicalPath(fallback), nil
			}
			workFallback := filepath.Join(l.workDir, str)
			if fileExists(workFallback) {
				return canonicalPath(workFallback), nil
			}
			return "", fmt.Errorf("target file %q not found (checked %s, %s, and %s)", str, cand, fallback, workFallback)
		}
		cand := filepath.Join(l.workDir, str)
		if !fileExists(cand) {
			return "", fmt.Errorf("target file %s does not exist", cand)
		}
		return canonicalPath(cand), nil
	}
	cand := filepath.Join(l.targetsDir, strings.ToLower(str)+".json")
	if !fileExists(cand) {
		return "", fmt.Errorf("target %q not found (%s): %w", str, cand, os.ErrNotExist)
	}
	return canonicalPath(cand), nil
}

func (l *targetLoader) resolveResourcePath(entry, specDir string) (string, error) {
	if entry == "" {
		return "", nil
	}
	if filepath.IsAbs(entry) {
		if !fileExists(entry) {
			return "", fmt.Errorf("file %s does not exist", entry)
		}
		return entry, nil
	}
	if specDir != "" {
		cand := filepath.Join(specDir, entry)
		if fileExists(cand) {
			canon := canonicalPath(cand)
			if isInsideDir(canon, l.targetsDir) {
				rel, err := filepath.Rel(l.rootDir, canon)
				if err == nil {
					return filepath.ToSlash(rel), nil
				}
			}
			return canon, nil
		}
	}
	fallback := filepath.Join(l.rootDir, entry)
	if fileExists(fallback) {
		return entry, nil
	}
	if specDir != "" && isInsideDir(specDir, l.targetsDir) {
		return entry, nil
	}
	if specDir != "" {
		return "", fmt.Errorf("file %q not found (checked %s and %s)", entry, filepath.Join(specDir, entry), fallback)
	}
	return "", fmt.Errorf("file %q not found (checked %s)", entry, fallback)
}

func (spec *TargetSpec) loadFile(loader *targetLoader, path string) (string, error) {
	fp, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fp.Close()
	if err := spec.load(fp); err != nil {
		return "", err
	}
	specDir := canonicalPath(filepath.Dir(path))
	if spec.LinkerScript != "" {
		resolved, err := loader.resolveResourcePath(spec.LinkerScript, specDir)
		if err != nil {
			return "", fmt.Errorf("%s: linkerscript: %w", path, err)
		}
		spec.LinkerScript = resolved
	}
	for i, ef := range spec.ExtraFiles {
		resolved, err := loader.resolveResourcePath(ef, specDir)
		if err != nil {
			return "", fmt.Errorf("%s: extra-files: %w", path, err)
		}
		spec.ExtraFiles[i] = resolved
	}
	if !isInsideDir(specDir, loader.targetsDir) {
		spec.TargetDir = specDir
	}
	return specDir, nil
}

// resolveInherits loads inherited targets, recursively.
func (spec *TargetSpec) resolveInherits(loader *targetLoader, baseDir string) error {
	// Save InheritableOnly and TargetDir before resolving, since they must not
	// propagate from parent to child.
	inheritableOnly := spec.InheritableOnly
	targetDir := spec.TargetDir

	var searchDirs []string
	seenDirs := make(map[string]bool)
	addSearchDir := func(d string) {
		if d != "" && !seenDirs[d] {
			seenDirs[d] = true
			searchDirs = append(searchDirs, d)
		}
	}
	addSearchDir(targetDir)

	// First create a new spec with all the inherited properties.
	newSpec := &TargetSpec{}
	for _, name := range spec.Inherits {
		resolvedPath, err := loader.resolveTargetPath(name, baseDir)
		if err != nil {
			return err
		}
		if loader.visiting[resolvedPath] {
			return fmt.Errorf("target inheritance cycle: %s", resolvedPath)
		}
		loader.visiting[resolvedPath] = true
		subtarget := &TargetSpec{}
		subDir, err := subtarget.loadFile(loader, resolvedPath)
		if err != nil {
			delete(loader.visiting, resolvedPath)
			return err
		}
		err = subtarget.resolveInherits(loader, subDir)
		delete(loader.visiting, resolvedPath)
		if err != nil {
			return err
		}
		for _, d := range subtarget.LinkerSearchDirs {
			addSearchDir(d)
		}
		err = newSpec.overrideProperties(subtarget)
		if err != nil {
			return err
		}
	}

	// When all properties are loaded, make sure they are properly inherited.
	err := newSpec.overrideProperties(spec)
	if err != nil {
		return err
	}
	*spec = *newSpec

	// Restore InheritableOnly, TargetDir, and merged LinkerSearchDirs.
	spec.InheritableOnly = inheritableOnly
	spec.TargetDir = targetDir
	spec.LinkerSearchDirs = searchDirs

	return nil
}

// Load a target specification.
func LoadTarget(options *Options) (*TargetSpec, error) {
	spec, err := loadTarget(options)
	if err != nil {
		return nil, err
	}
	// -libc only selects between musl and glibc on the default linux
	// target. Reject it where it would otherwise be ignored.
	if options.Libc != "" && spec.Libc != options.Libc {
		target := options.Target
		if target == "" {
			target = options.GOOS + "/" + options.GOARCH
		}
		return nil, fmt.Errorf("-libc=%s is not supported for %s", options.Libc, target)
	}
	if err := checkStackSize(spec.DefaultStackSize); err != nil {
		return nil, fmt.Errorf("invalid default-stack-size: %w", err)
	}
	if err := checkStackSize(options.StackSize); err != nil {
		return nil, fmt.Errorf("invalid -stack-size: %w", err)
	}
	return spec, nil
}

func loadTarget(options *Options) (*TargetSpec, error) {
	if options.Target == "" && options.GOARCH == "wasm" {
		// Set a specific target if we're building from a known GOOS/GOARCH
		// combination that is defined in a target JSON file.
		switch options.GOOS {
		case "js":
			options.Target = "wasm"
		case "wasip1":
			options.Target = "wasip1"
		case "wasip2":
			options.Target = "wasip2"
		case "wasip3":
			options.Target = "wasip3"
		default:
			return nil, errors.New("GOARCH=wasm but GOOS is not set correctly. Please set GOOS to js, wasip1, wasip2, or wasip3.")
		}
	}

	if options.Target == "" {
		return defaultTarget(options)
	}

	loader, err := newTargetLoader(options)
	if err != nil {
		return nil, err
	}
	targetPath, err := loader.resolveTargetPath(options.Target, "")
	if err != nil {
		return nil, err
	}
	loader.visiting[targetPath] = true
	spec := &TargetSpec{}
	specDir, err := spec.loadFile(loader, targetPath)
	if err != nil {
		delete(loader.visiting, targetPath)
		return nil, err
	}
	// Successfully loaded this target. Make sure it includes all parents as
	// specified in the "inherits" key.
	err = spec.resolveInherits(loader, specDir)
	delete(loader.visiting, targetPath)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", options.Target, err)
	}
	switch spec.PanicUnwind {
	case "", "auto", "explicit", "none":
	default:
		return nil, fmt.Errorf("%s: invalid panic-unwind option %q", options.Target, spec.PanicUnwind)
	}
	switch spec.Opt {
	case "0", "1", "2", "s", "z":
	case "":
		if !spec.InheritableOnly {
			return nil, fmt.Errorf("%s: opt is not set", options.Target)
		}
	default:
		return nil, fmt.Errorf("%s: invalid opt %q", options.Target, spec.Opt)
	}
	for _, flag := range spec.CFlags {
		if strings.HasPrefix(flag, "-march=") {
			return nil, fmt.Errorf("%s: use the arch property instead of %s in cflags", options.Target, flag)
		}
	}

	if spec.Scheduler == "asyncify" {
		spec.ExtraFiles = append(spec.ExtraFiles, "src/internal/task/task_asyncify_wasm.S")
	}

	return spec, nil
}

// GetTargetSpecs retrieves target specifications from the targets directory
// under root.  Only valid target JSON files are considered, and the function
// returns a map of target names to their respective TargetSpec.
func GetTargetSpecs(root string) (map[string]*TargetSpec, error) {
	dir := filepath.Join(root, "targets")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("could not list targets: %w", err)
	}

	maps := map[string]*TargetSpec{}
	for _, entry := range entries {
		entryInfo, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("could not get entry info: %w", err)
		}
		if !entryInfo.Mode().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			// Only inspect JSON files.
			continue
		}
		path := filepath.Join(dir, entry.Name())

		spec, err := LoadTarget(&Options{Target: path})
		if err != nil {
			return nil, fmt.Errorf("could not list target: %w", err)
		}

		if spec.InheritableOnly {
			// Skip targets that are only meant to be inherited from, not used directly.
			continue
		}

		name := entry.Name()
		name = name[:len(name)-5]
		maps[name] = spec
	}
	return maps, nil
}

// glibcMultiarchDirs are the Debian and Ubuntu multiarch directories that
// hold libc.so and the crt objects for each GOARCH.
var glibcMultiarchDirs = map[string]string{
	"amd64": "/usr/lib/x86_64-linux-gnu",
	"arm64": "/usr/lib/aarch64-linux-gnu",
}

// glibcLibDirs returns the directories to search for the glibc of goarch.
// Most other distributions use a flat lib64 or lib. Those hold the host
// libraries, so they are only searched for a native build. lib64 comes first
// because on Fedora lib holds the i686 libraries.
func glibcLibDirs(goarch, hostGOARCH string) []string {
	dirs := []string{glibcMultiarchDirs[goarch]}
	if goarch == hostGOARCH {
		dirs = append(dirs, "/usr/lib64", "/usr/lib")
	}
	return dirs
}

// GlibcLibDir returns the directory holding the glibc startup objects and
// libc.so for goarch, for -libc=glibc. crt1.o is what it looks for, because
// that is the object that must be linked; libc.so and the other crt files sit
// beside it.
func GlibcLibDir(goarch string) (string, error) {
	dirs := glibcLibDirs(goarch, runtime.GOARCH)
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, "crt1.o")); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("could not find glibc crt1.o for %s in any of %v", goarch, dirs)
}

// glibcDynamicLinkers is the path to ld.so per GOARCH, used by -libc=glibc.
// These are fixed by each architecture's ABI rather than by the distribution,
// which is why they can be a table rather than something to go looking for.
// Only 64-bit architectures are listed: on 32-bit glibc off_t is 32 bits
// unless _FILE_OFFSET_BITS=64 is set, but the runtime passes a 64-bit offset
// to mmap.
var glibcDynamicLinkers = map[string]string{
	"amd64": "/lib64/ld-linux-x86-64.so.2",
	"arm64": "/lib/ld-linux-aarch64.so.1",
}

// Load a target from environment variables (which default to
// runtime.GOOS/runtime.GOARCH).
func defaultTarget(options *Options) (*TargetSpec, error) {
	spec := TargetSpec{
		GOOS:             options.GOOS,
		GOARCH:           options.GOARCH,
		BuildTags:        []string{options.GOOS, options.GOARCH},
		Linker:           "cc",
		DefaultStackSize: 1024 * 64, // 64kB
		Opt:              "s",
		GDB:              []string{"gdb"},
		PortReset:        "false",
	}

	// Configure target based on GOARCH.
	var llvmarch string
	switch options.GOARCH {
	case "386":
		llvmarch = "i386"
		spec.CPU = "pentium4"
		spec.Features = "+cmov,+cx8,+fxsr,+mmx,+sse,+sse2,+x87"
	case "amd64":
		llvmarch = "x86_64"
		spec.CPU = "x86-64"
		spec.Features = "+cmov,+cx8,+fxsr,+mmx,+sse,+sse2,+x87"
	case "arm":
		spec.CPU = "generic"
		spec.CFlags = append(spec.CFlags, "-fno-unwind-tables", "-fno-asynchronous-unwind-tables")
		subarch := strings.Split(options.GOARM, ",")
		if len(subarch) > 2 {
			return nil, fmt.Errorf("invalid GOARM=%s, must be of form <num>,[hardfloat|softfloat]", options.GOARM)
		}
		archLevel := subarch[0]
		var fpu string
		if len(subarch) >= 2 {
			fpu = subarch[1]
		} else {
			// Pick the default fpu value: softfloat for armv5 and hardfloat
			// above that.
			if archLevel == "5" {
				fpu = "softfloat"
			} else {
				fpu = "hardfloat"
			}
		}
		switch fpu {
		case "softfloat":
			spec.CFlags = append(spec.CFlags, "-msoft-float")
			spec.SoftFloat = true
		case "hardfloat":
			// Hardware floating point support is the default everywhere except
			// on ARMv5 where it needs to be enabled explicitly.
			if archLevel == "5" {
				spec.CFlags = append(spec.CFlags, "-mfpu=vfpv2")
			}
		default:
			return nil, fmt.Errorf("invalid extension GOARM=%s, must be softfloat or hardfloat", options.GOARM)
		}
		switch archLevel {
		case "5":
			llvmarch = "armv5"
			if spec.SoftFloat {
				spec.Features = "+armv5t,+soft-float,+strict-align,-aes,-bf16,-d32,-dotprod,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-mve,-mve.fp,-neon,-sha2,-thumb-mode,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			} else {
				spec.Features = "+armv5t,+fp64,+strict-align,+vfp2,+vfp2sp,-aes,-d32,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fullfp16,-neon,-sha2,-thumb-mode,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			}
		case "6":
			llvmarch = "armv6"
			if spec.SoftFloat {
				spec.Features = "+armv6,+dsp,+soft-float,+strict-align,-aes,-bf16,-d32,-dotprod,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-mve,-mve.fp,-neon,-sha2,-thumb-mode,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			} else {
				spec.Features = "+armv6,+dsp,+fp64,+strict-align,+vfp2,+vfp2sp,-aes,-d32,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fullfp16,-neon,-sha2,-thumb-mode,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			}
		case "7":
			llvmarch = "armv7"
			if spec.SoftFloat {
				spec.Features = "+armv7-a,+dsp,+soft-float,-aes,-bf16,-d32,-dotprod,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fp64,-fpregs,-fullfp16,-mve,-mve.fp,-neon,-sha2,-thumb-mode,-vfp2,-vfp2sp,-vfp3,-vfp3d16,-vfp3d16sp,-vfp3sp,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			} else {
				spec.Features = "+armv7-a,+d32,+dsp,+fp64,+neon,+vfp2,+vfp2sp,+vfp3,+vfp3d16,+vfp3d16sp,+vfp3sp,-aes,-fp-armv8,-fp-armv8d16,-fp-armv8d16sp,-fp-armv8sp,-fp16,-fp16fml,-fullfp16,-sha2,-thumb-mode,-vfp4,-vfp4d16,-vfp4d16sp,-vfp4sp"
			}
			if llvm.VersionMajor >= 21 {
				spec.Features += ",+read-tp-tpidruro"
			}
		default:
			return nil, fmt.Errorf("invalid GOARM=%s, must be of form <num>,[hardfloat|softfloat] where num is 5, 6, or 7", options.GOARM)
		}
	case "arm64":
		spec.CPU = "generic"
		llvmarch = "aarch64"
		if options.GOOS == "darwin" {
			spec.Features = "+ete,+fp-armv8,+neon,+trbe,+v8a"
			// Looks like Apple prefers to call this architecture ARM64
			// instead of AArch64.
			llvmarch = "arm64"
		} else if options.GOOS == "windows" {
			spec.Features = "+ete,+fp-armv8,+neon,+trbe,+v8a,-fmv"
		} else { // linux
			spec.Features = "+ete,+fp-armv8,+neon,+trbe,+v8a,-fmv,-outline-atomics"
		}
	case "mips", "mipsle":
		spec.CPU = "mips32"
		spec.CFlags = append(spec.CFlags, "-fno-pic")
		if options.GOARCH == "mips" {
			llvmarch = "mips" // big endian
		} else {
			llvmarch = "mipsel" // little endian
		}
		switch options.GOMIPS {
		case "hardfloat":
			spec.Features = "+fpxx,+mips32,+nooddspreg,-noabicalls"
		case "softfloat":
			spec.SoftFloat = true
			spec.Features = "+mips32,+soft-float,-noabicalls"
			spec.CFlags = append(spec.CFlags, "-msoft-float")
		default:
			return nil, fmt.Errorf("invalid GOMIPS=%s: must be hardfloat or softfloat", options.GOMIPS)
		}
	case "wasm":
		return nil, fmt.Errorf("GOARCH=wasm but GOOS is unset. Please set GOOS to js, wasip1, wasip2, or wasip3.")
	default:
		return nil, fmt.Errorf("unknown GOARCH=%s", options.GOARCH)
	}

	// Configure target based on GOOS.
	llvmos := options.GOOS
	llvmvendor := "unknown"
	switch options.GOOS {
	case "darwin":
		spec.GC = "boehm"
		platformVersion := "10.12.0"
		if options.GOARCH == "arm64" {
			platformVersion = "11.0.0" // first macosx platform with arm64 support
		}
		llvmvendor = "apple"
		spec.Scheduler = "threads"
		spec.Linker = "ld.lld"
		spec.Libc = "darwin-libSystem"
		// Use macosx* instead of darwin, otherwise darwin/arm64 will refer to
		// iOS!
		llvmos = "macosx" + platformVersion
		spec.LDFlags = append(spec.LDFlags,
			"-flavor", "darwin",
			"-dead_strip",
			// LLVM can emit invalid AdrpAdd hints, see
			// https://github.com/llvm/llvm-project/issues/249181
			"-ignore_optimization_hints",
			"-arch", llvmarch,
			"-platform_version", "macos", platformVersion, platformVersion,
		)
		spec.ExtraFiles = append(spec.ExtraFiles,
			"src/internal/futex/futex_darwin.c",
			"src/internal/task/task_threads.c",
			"src/runtime/cpuprof.c",
			"src/runtime/cpuprof_darwin.c",
			"src/runtime/os_darwin.c",
			"src/runtime/runtime_unix.c",
			"src/runtime/signal.c")
	case "linux":
		spec.GC = "boehm"
		spec.Scheduler = "threads"
		spec.Linker = "ld.lld"
		spec.RTLib = "compiler-rt"
		spec.Libc = "musl"
		if options.Libc == "glibc" {
			linker, ok := glibcDynamicLinkers[options.GOARCH]
			if !ok {
				return nil, fmt.Errorf("-libc=glibc is not supported on GOARCH=%s: supported values are amd64, arm64", options.GOARCH)
			}
			spec.Libc = "glibc"
			libDir, err := GlibcLibDir(options.GOARCH)
			if err != nil {
				return nil, err
			}
			// -L because ld.lld does not search the system library
			// directories by itself, the way a compiler driver would.
			// Without --dynamic-linker lld emits no PT_INTERP, and the
			// shared libraries are never resolved.
			spec.LDFlags = append(spec.LDFlags, "-L"+libDir, "-lc", "-lm", "-lpthread", "--dynamic-linker="+linker)
		}
		// debuginfod, perf and systemd-coredump use the GNU build ID to locate debug info.
		// A tinygo-built tinygo also uses it as its cache key, see builder.ReadBuildID.
		spec.LDFlags = append(spec.LDFlags, "--gc-sections", "--build-id")
		if options.GOARCH == "arm64" {
			// Disable outline atomics. For details, see:
			// https://cpufun.substack.com/p/atomics-in-aarch64
			// A better way would be to fully support outline atomics, which
			// makes atomics slightly more efficient on systems with many cores.
			// But the instructions are only supported on newer aarch64 CPUs, so
			// this feature is normally put in a system library which does
			// feature detection for you.
			// We take the lazy way out and simply disable this feature, instead
			// of enabling it in compiler-rt (which is a bit more complicated).
			// We don't really need this feature anyway as we don't even support
			// proper threading.
			spec.CFlags = append(spec.CFlags, "-mno-outline-atomics")
		}
		spec.ExtraFiles = append(spec.ExtraFiles,
			"src/internal/futex/futex_linux.c",
			"src/internal/task/task_threads.c",
			"src/runtime/cpuprof.c",
			"src/runtime/cpuprof_linux.c",
			"src/runtime/runtime_unix.c",
			"src/runtime/signal.c")
	case "windows":
		spec.GC = "boehm"
		spec.Scheduler = "tasks"
		spec.Linker = "ld.lld"
		spec.Libc = "mingw-w64"
		switch options.GOARCH {
		case "386":
			spec.LDFlags = append(spec.LDFlags,
				"-m", "i386pe",
				"--major-os-version", "4",
				"--major-subsystem-version", "4",
			)
			// __udivdi3 is not present in ucrt it seems.
			spec.RTLib = "compiler-rt"
		case "amd64":
			// Note: using a medium code model, low image base and no ASLR
			// because Go doesn't really need those features. ASLR patches
			// around issues for unsafe languages like C/C++ that are not
			// normally present in Go (without explicitly opting in).
			// For more discussion:
			// https://groups.google.com/g/Golang-nuts/c/Jd9tlNc6jUE/m/Zo-7zIP_m3MJ?pli=1
			spec.LDFlags = append(spec.LDFlags,
				"-m", "i386pep",
				"--image-base", "0x400000",
			)
			spec.RTLib = "compiler-rt"
		case "arm64":
			spec.LDFlags = append(spec.LDFlags,
				"-m", "arm64pe",
			)
			spec.RTLib = "compiler-rt"
		}
		spec.LDFlags = append(spec.LDFlags,
			"-Bdynamic",
			"--gc-sections",
			"--no-insert-timestamp",
			"--no-dynamicbase",
		)
		spec.ExtraFiles = append(spec.ExtraFiles,
			"src/runtime/runtime_windows.c")
	case "wasm", "wasip1", "wasip2", "wasip3":
		return nil, fmt.Errorf("GOOS=%s but GOARCH is unset. Please set GOARCH to wasm", options.GOOS)
	default:
		return nil, fmt.Errorf("unknown GOOS=%s", options.GOOS)
	}

	// Target triples (which actually have four components, but are called
	// triples for historical reasons) have the form:
	//   arch-vendor-os-environment
	spec.Triple = llvmarch + "-" + llvmvendor + "-" + llvmos
	if options.GOOS == "windows" {
		spec.Triple += "-gnu"
	} else if options.GOOS == "linux" {
		// We use musl on Linux by default (not glibc) so we should use
		// -musleabi* instead of -gnueabi*. Under -libc=glibc it is the
		// other way around: the triple has to say gnu, both so that clang
		// lays out ABI-visible types the way glibc does and so that the
		// cached compiler-rt and libc builds are keyed separately from the
		// musl ones.
		// The *hf suffix selects between soft/hard floating point ABI.
		switch {
		case spec.Libc == "glibc":
			spec.Triple += "-gnu"
		case spec.SoftFloat:
			spec.Triple += "-musleabi"
		default:
			spec.Triple += "-musleabihf"
		}
	}

	// Add extra assembly files (needed for the scheduler etc).
	if options.GOARCH != "wasm" {
		suffix := ""
		if options.GOOS == "windows" && options.GOARCH == "amd64" {
			// Windows uses a different calling convention on amd64 from other
			// operating systems so we need separate assembly files.
			suffix = "_windows"
		}
		asmGoarch := options.GOARCH
		if options.GOARCH == "mips" || options.GOARCH == "mipsle" {
			asmGoarch = "mipsx"
		}
		spec.ExtraFiles = append(spec.ExtraFiles, "src/runtime/asm_"+asmGoarch+suffix+".S")
		spec.ExtraFiles = append(spec.ExtraFiles, "src/internal/task/task_stack_"+asmGoarch+suffix+".S")
	}

	// Configure the emulator.
	if options.GOARCH != runtime.GOARCH {
		// Some educated guesses as to how to invoke helper programs.
		spec.GDB = []string{"gdb-multiarch"}
		if options.GOOS == "linux" {
			switch options.GOARCH {
			case "386":
				// amd64 can _usually_ run 32-bit programs, so skip the emulator in that case.
				if runtime.GOARCH != "amd64" {
					// With guest_base 0, qemu fails the bdwgc mmap hint 0x1000 with EPERM.
					// See https://github.com/tinygo-org/tinygo/issues/4969.
					spec.Emulator = "qemu-i386 -B 0x10000000 {}"
				}
			case "amd64":
				spec.Emulator = "qemu-x86_64 {}"
			case "arm":
				spec.Emulator = "qemu-arm {}"
			case "arm64":
				spec.Emulator = "qemu-aarch64 {}"
			case "mips":
				spec.Emulator = "qemu-mips {}"
			case "mipsle":
				spec.Emulator = "qemu-mipsel {}"
			}
		}
	}
	if options.GOOS != runtime.GOOS {
		if options.GOOS == "windows" {
			spec.Emulator = "wine {}"
		}
	}

	return &spec, nil
}

// LookupGDB looks up a gdb executable.
func (spec *TargetSpec) LookupGDB() (string, error) {
	if len(spec.GDB) == 0 {
		return "", errors.New("gdb not configured in the target specification")
	}
	for _, d := range spec.GDB {
		_, err := exec.LookPath(d)
		if err == nil {
			return d, nil
		}
	}
	return "", errors.New("no gdb found configured in the target specification (" + strings.Join(spec.GDB, ", ") + ")")
}
