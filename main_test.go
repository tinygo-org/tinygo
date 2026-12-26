package main

// This file tests the compiler by running Go files in testdata/*.go and
// comparing their output with the expected output in testdata/*.txt.

import (
	"bufio"
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"debug/pe"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aykevl/go-wasm"
	"github.com/rogpeppe/go-internal/diff"
	"github.com/tinygo-org/tinygo/builder"
	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/diagnostics"
	"github.com/tinygo-org/tinygo/goenv"
)

const TESTDATA = "testdata"

var testTarget = flag.String("target", "", "override test target")

func TestBuildAndRunBuildErrorReturnsNil(t *testing.T) {
	config := &compileopts.Config{
		Options: &compileopts.Options{Semaphore: sema},
		Target:  &compileopts.TargetSpec{Libc: "unknown"},
	}
	result, err := buildAndRun("", config, io.Discard, nil, nil, 0, func(cmd *exec.Cmd, result *builder.BuildResult) error {
		t.Fatal("run callback called after a build error")
		return nil
	})
	if err == nil || err.Error() != "unknown libc: unknown" {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil result on build error, got %+v", result)
	}
}

func TestNoHeapAfterInterfaceLowering(t *testing.T) {
	t.Parallel()

	options := optionsFromTarget("cortex-m-qemu", sema)
	options.Opt = "0"
	options.GC = "none"
	options.Scheduler = "none"

	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out.elf")
	if err := Build("testdata/escape-noheap-interface.go", out, config); err != nil {
		t.Fatal(err)
	}
}

func TestFlashRejectsUnsupportedFirmwareExtension(t *testing.T) {
	err := Flash("testdata/print.go", "", "firmware.bin", &compileopts.Options{Target: "pico", Semaphore: sema})
	want := "target pico does not support firmware output extension .bin; use .elf, .hex, or .uf2"
	if err == nil || err.Error() != want {
		t.Fatalf("Flash() error = %v, want %q", err, want)
	}
}

func TestValidateSupportedFirmwareOutput(t *testing.T) {
	config, err := builder.NewConfig(&compileopts.Options{Target: "pico", Opt: "z", Semaphore: sema})
	if err != nil {
		t.Fatal(err)
	}
	if err := config.ValidateOutputExtension(".uf2"); err != nil {
		t.Fatalf("ValidateOutputExtension() rejected supported UF2 output: %v", err)
	}
	if err := validateOutputFormat("firmware.uf2", ".uf2"); err != nil {
		t.Fatalf("validateOutputFormat() rejected supported UF2 output: %v", err)
	}
}

func TestBuildOutputDirectoryWithFirmwareSuffix(t *testing.T) {
	outputDir := filepath.Join(t.TempDir(), "output.bin")
	if err := os.Mkdir(outputDir, 0700); err != nil {
		t.Fatal(err)
	}
	config, err := builder.NewConfig(&compileopts.Options{Target: "pico", Opt: "z", Semaphore: sema})
	if err != nil {
		t.Fatal(err)
	}
	err = Build("does/not/exist", outputDir, config)
	if err == nil || strings.Contains(err.Error(), "does not support firmware output extension") {
		t.Fatalf("Build() error = %v, want a package-loading error rather than an extension error", err)
	}
}

func TestGoFileArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{nil, nil},
		{[]string{"."}, nil},
		{[]string{"main.go"}, []string{"main.go"}},
		{[]string{"main.go", "message.go"}, []string{"main.go", "message.go"}},
		{[]string{"main.go", "."}, nil},
	} {
		if got := goFileArgs(tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("goFileArgs(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}

	for _, tc := range []struct {
		args        []string
		wantFiles   []string
		wantCmdArgs []string
	}{
		{[]string{"main.go"}, []string{"main.go"}, []string{}},
		{[]string{"main.go", "message.go", "arg"}, []string{"main.go", "message.go"}, []string{"arg"}},
		{[]string{"main.go", "-v", "other.go"}, []string{"main.go"}, []string{"-v", "other.go"}},
		{[]string{".", "main.go"}, nil, []string{".", "main.go"}},
	} {
		files, cmdArgs := runGoFileArgs(tc.args)
		if !slices.Equal(files, tc.wantFiles) || !slices.Equal(cmdArgs, tc.wantCmdArgs) {
			t.Errorf("runGoFileArgs(%q) = %q, %q, want %q, %q", tc.args, files, cmdArgs, tc.wantFiles, tc.wantCmdArgs)
		}
	}

	options := &compileopts.Options{}
	if got := setGoFiles(options, []string{"main_test.go", "main.go"}); got != "main.go" {
		t.Errorf("setGoFiles named the output after %q, want main.go", got)
	}
	if !slices.Equal(options.GoFiles, []string{"main_test.go", "main.go"}) {
		t.Errorf("setGoFiles set GoFiles to %q", options.GoFiles)
	}
}

func TestMultipleFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"main.go":       "package main\n\nimport \"os\"\n\nfunc main() {\n\tprintln(message, os.Args[1])\n}\n",
		"message.go":    "package main\n\nconst message = \"hello from both files\"\n",
		"main_test.go":  "package main\n",
		"sub/second.go": "package main\n",
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	outpath := filepath.Join(dir, "out")
	cmd := trimPathCommand(t, dir, "build", "-o", outpath, "main.go", "message.go")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(outpath); err != nil {
		t.Fatal(err)
	}

	cmd = trimPathCommand(t, dir, "run", "message.go", "main.go", "arg")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, output)
	}
	if got, want := strings.TrimSpace(string(output)), "hello from both files arg"; got != want {
		t.Errorf("run output = %q, want %q", got, want)
	}

	// Without -o, or with -o naming a directory, the binary is named after
	// the first file that is not a test file.
	options := optionsFromTarget(*testTarget, sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	ext := config.DefaultBinaryExtension()
	cmd = trimPathCommand(t, dir, "build", "main_test.go", "message.go", "main.go")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build without -o failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(dir, "message"+ext)); err != nil {
		t.Error(err)
	}
	outdir := filepath.Join(dir, "outdir")
	if err := os.Mkdir(outdir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd = trimPathCommand(t, dir, "build", "-o", outdir, "main.go", "message.go")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build -o dir failed: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(outdir, "main"+ext)); err != nil {
		t.Error(err)
	}

	// As with go build, the files must be in one directory and go run
	// rejects test files.
	cmd = trimPathCommand(t, dir, "build", "-o", outpath, "main.go", "sub/second.go")
	output, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "named files must all be in one directory") {
		t.Errorf("build of files in two directories: err = %v, output:\n%s", err, output)
	}
	cmd = trimPathCommand(t, dir, "run", "main.go", "message.go", "main_test.go")
	output, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "cannot run *_test.go files (main_test.go)") {
		t.Errorf("run with a test file: err = %v, output:\n%s", err, output)
	}
	cmd = trimPathCommand(t, dir, "build", "main.go", ".")
	output, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "build only accepts a single package or a list of .go files") {
		t.Errorf("build of a file and a package: err = %v, output:\n%s", err, output)
	}
}

var supportedLinuxArches = map[string]string{
	"AMD64Linux": "linux/amd64",
	"X86Linux":   "linux/386",
	"ARMLinux":   "linux/arm/6",
	"ARM64Linux": "linux/arm64",
	"MIPSLinux":  "linux/mips/hardfloat",
}

var sema = make(chan struct{}, runtime.NumCPU())

func TestPrepareFlashCommand(t *testing.T) {
	const binary = `C:\build dir\firmware.hex`
	const port = `\\.\COM 3`
	for _, tc := range []struct {
		name     string
		command  string
		port     string
		want     []string
		wantPort string
		err      string
	}{
		{
			name:     "quoted paths and placeholders",
			command:  `'C:\Program Files\flasher.exe' --port={port} --file={hex} --label=a\ b # ignored`,
			port:     port,
			want:     []string{`C:\Program Files\flasher.exe`, "--port=" + port, "--file=" + binary, "--label=a b"},
			wantPort: port,
		},
		{
			name:    "no port",
			command: `flasher "{hex}"`,
			want:    []string{"flasher", binary},
		},
		{
			name:    "unclosed quote before port lookup",
			command: `flasher "{port}`,
			err:     "could not parse flash command",
		},
		{
			name:    "missing arguments",
			command: `flasher`,
			err:     "invalid flash command",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &compileopts.TargetSpec{FlashCommand: tc.command}
			got, gotPort, err := prepareFlashCommand(target, ".hex", binary, tc.port)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("prepareFlashCommand() error = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) || gotPort != tc.wantPort {
				t.Errorf("prepareFlashCommand() = %q, %q, want %q, %q", got, gotPort, tc.want, tc.wantPort)
			}
		})
	}
}

func TestPrepareFlashCommandBuiltin(t *testing.T) {
	target, err := compileopts.LoadTarget(&compileopts.Options{Target: "arduino-uno"})
	if err != nil {
		t.Fatal(err)
	}
	const binary = `C:\build dir\firmware.hex`
	const port = `\\.\COM 3`
	got, gotPort, err := prepareFlashCommand(target, ".hex", binary, port)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"avrdude", "-c", "arduino", "-p", "atmega328p", "-P", port, "-U", "flash:w:" + binary + ":i"}
	if !slices.Equal(got, want) || gotPort != port {
		t.Errorf("prepareFlashCommand() = %q, %q, want %q, %q", got, gotPort, want, port)
	}
}

func TestParseGoLinkFlag(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want []string
		err  string
	}{
		{name: "empty"},
		{name: "windows-path", in: `-extldflags=-LC:\x\lib`, want: []string{`-LC:\x\lib`}},
		{
			name: "quoted-windows-paths",
			in:   `-extldflags '-LC:\x\lib "-LC:\Program Files\x"'`,
			want: []string{`-LC:\x\lib`, `-LC:\Program Files\x`},
		},
		{
			name: "literal-quotes-and-backslashes",
			in:   `-extldflags '-DNAME="value" a\ b ""'`,
			want: []string{`-DNAME="value"`, `a\`, "b", ""},
		},
		{
			name: "unterminated-ldflags",
			in:   `-extldflags 'abc`,
			err:  "unterminated ' string",
		},
		{
			name: "unterminated-extldflags",
			in:   `-extldflags "'abc"`,
			err:  "could not parse -extldflags: unterminated ' string",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got, err := parseGoLinkFlag(tc.in)
			if tc.err != "" {
				if err == nil || err.Error() != tc.err {
					t.Fatalf("parseGoLinkFlag(%q) error = %v, want %q", tc.in, err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("external flags = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("global-values", func(t *testing.T) {
		got, _, err := parseGoLinkFlag(`-X main.version=1.0 -X 'example.com/app.name=hello world' -X 'main.path=C:\x\lib'`)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]map[string]string{
			"main":            {"version": "1.0", "path": `C:\x\lib`},
			"example.com/app": {"name": "hello world"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("global values = %v, want %v", got, want)
		}
	})
}

func TestTrimPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var binaries [][]byte
	options := optionsFromTarget(*testTarget, sema)
	options.TrimPath = true
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}

	libraries := goenv.Get("GOCACHE")
	var cacheEnv []string
	for _, build := range []struct{ name, cache string }{
		{"a", "cache"},
		{"b", "bc"}, // The cache path starts with the module path, see tinygo-org/tinygo#6154.
	} {
		dir := filepath.Join(root, build.name)
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(TESTDATA, "trimpath"))); err != nil {
			t.Fatal(err)
		}

		outpath := filepath.Join(root, build.name+".out")
		cmd := trimPathCommand(t, dir, "build", "-trimpath", "-p=4", "-o", outpath, ".")
		cache := filepath.Join(root, build.cache)
		cacheEnv = []string{"XDG_CACHE_HOME=" + cache, "HOME=" + cache, "LocalAppData=" + cache}
		cmd.Env = append(cmd.Env, cacheEnv...)
		cmd.Env = append(cmd.Env, "CGO_CFLAGS=-iquoteinclude -includestdint.h -imacros relative.h")
		libraries = copyCLibraries(t, config, libraries, cache)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, output)
		}
		binary, err := os.ReadFile(outpath)
		if err != nil {
			t.Fatal(err)
		}
		for _, localPath := range []string{root, goenv.Get("GOROOT"), goenv.Get("TINYGOROOT"), goenv.Get("GOCACHE")} {
			if bytes.Contains(binary, []byte(localPath)) || bytes.Contains(binary, []byte(filepath.ToSlash(localPath))) {
				t.Errorf("trimmed binary contains local path %q", localPath)
			}
		}
		binaries = append(binaries, binary)
	}

	if !bytes.Equal(binaries[0], binaries[1]) {
		t.Error("trimmed binaries built in different directories are not identical")
	}
	if config.GOOS() != "darwin" {
		files := trimPathDWARFFiles(t, filepath.Join(root, "a.out"), config.GOOS())
		headerPath := "/_/example.com/dependency@v1.2.3/include/shared.h"
		if config.GOOS() == "windows" {
			headerPath = "//_/_/example.com/dependency@v1.2.3/include/shared.h"
		}
		for _, want := range []string{
			"example.com/trimpath/main.go",
			"example.com/dependency@v1.2.3/subpackage/dependency.go",
			headerPath,
		} {
			if !slices.Contains(files, want) {
				t.Errorf("missing DWARF path %q in %v", want, files)
			}
		}
		for _, file := range files {
			if strings.Contains(file, filepath.ToSlash(root)) || strings.Count(file, "example.com/") > 1 {
				t.Errorf("invalid DWARF path %q", file)
			}
		}
	}

	dir := filepath.Join(root, "b")
	for _, trim := range []bool{false, true} {
		outpath := filepath.Join(root, "nodebug.out")
		args := []string{"build", "-no-debug", "-o", outpath}
		if trim {
			args = append(args, "-trimpath")
		}
		cmd := trimPathCommand(t, dir, append(args, ".")...)
		if trim {
			// Reuse the trimmed C libraries.
			cmd.Env = append(cmd.Env, cacheEnv...)
		}
		cmd.Env = append(cmd.Env, "CGO_CFLAGS=-iquoteinclude -includestdint.h -imacros relative.h")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, output)
		}
		binary, err := os.ReadFile(outpath)
		if err != nil {
			t.Fatal(err)
		}
		containsPath := bytes.Contains(binary, []byte(dir)) || bytes.Contains(binary, []byte(filepath.ToSlash(dir)))
		if containsPath == trim {
			t.Errorf("trimpath=%v: contains local __FILE__ path=%v", trim, containsPath)
		}
	}
}

// copyCLibraries copies the compiled C libraries to a new user cache directory,
// except bdwgc. It returns the TinyGo cache directory in userCache.
func copyCLibraries(t *testing.T, config *compileopts.Config, from, userCache string) string {
	t.Helper()
	if runtime.GOOS == "darwin" {
		userCache = filepath.Join(userCache, "Library", "Caches")
	}
	cache := filepath.Join(userCache, "tinygo")
	// Reuse the C libraries, they dominate the build time.
	// Each build compiles bdwgc, to detect paths that vary between library builds.
	for _, library := range []string{"compiler-rt", "mingw-w64", "musl", "picolibc", "wasmbuiltins", config.WasiLibcName()} {
		libraryName := filepath.Base(config.LibraryPath(library))
		libraryPath := filepath.Join(from, libraryName)
		if _, err := os.Stat(filepath.Join(libraryPath, "lib.a")); err != nil {
			continue
		}
		if err := os.CopyFS(filepath.Join(cache, libraryName), os.DirFS(libraryPath)); err != nil {
			t.Fatal(err)
		}
	}
	return cache
}

func TestUntrimmedBuildReproducible(t *testing.T) {
	t.Parallel()
	options := optionsFromTarget(*testTarget, sema)
	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}
	if config.GOOS() == "darwin" {
		t.Skip("untrimmed darwin binaries store object file paths")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "src")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(TESTDATA, "trimpath"))); err != nil {
		t.Fatal(err)
	}
	// Only the temporary directories of the two builds differ.
	cache := filepath.Join(root, "cache")
	libraries := goenv.Get("GOCACHE")
	var binaries [][]byte
	for i := range 2 {
		libraries = copyCLibraries(t, config, libraries, cache)
		outpath := filepath.Join(root, fmt.Sprintf("%d.out", i))
		cmd := trimPathCommand(t, dir, "build", "-p=4", "-o", outpath, ".")
		cmd.Env = append(cmd.Env, "XDG_CACHE_HOME="+cache, "HOME="+cache, "LocalAppData="+cache)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, output)
		}
		binary, err := os.ReadFile(outpath)
		if err != nil {
			t.Fatal(err)
		}
		binaries = append(binaries, binary)
		used := filepath.Join(root, fmt.Sprintf("cache-%d", i))
		if err := os.Rename(cache, used); err != nil {
			t.Fatal(err)
		}
		libraries = used + strings.TrimPrefix(libraries, cache)
	}
	if !bytes.Equal(binaries[0], binaries[1]) {
		t.Error("untrimmed binaries built from an empty cache are not identical")
	}
}

func TestTrimPathStackSizes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	source := `package main
func main() {
	done := make(chan int)
	go func() { done <- 42 }()
	println(<-done)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	outpath := filepath.Join(dir, "main.elf")
	// The builder tests use the same C libraries.
	cmd := trimPathCommand(t, dir, "build", "-target=microbit", "-trimpath", "-o", outpath, "main.go")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}
	file, err := elf.Open(outpath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if section := file.Section(".tinygo_stacksizes"); section == nil || section.Size == 0 {
		t.Fatal("missing automatic stack-size data")
	}
	binary, err := os.ReadFile(outpath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(binary, []byte("task_stack.go")) {
		t.Fatal("missing stack-size source file")
	}
	sourceDir := filepath.Join(goenv.Get("TINYGOROOT"), "src")
	if bytes.Contains(binary, []byte(sourceDir)) || bytes.Contains(binary, []byte(filepath.ToSlash(sourceDir))) {
		t.Error("trimmed binary contains local runtime source directory")
	}
}

func trimPathCommand(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	options := optionsFromTarget(*testTarget, sema)
	if options.Target != "" {
		args = slices.Insert(args, 1, "-target="+options.Target)
	}
	cmd := exec.Command(os.Args[0], append([]string{"test-main"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"TINYGOROOT="+goenv.Get("TINYGOROOT"),
		"GOPATH="+goenv.Get("GOPATH"),
		"GOOS="+options.GOOS,
		"GOARCH="+options.GOARCH,
		"GOARM="+options.GOARM,
	)
	return cmd
}

func trimPathDWARFFiles(t *testing.T, filename, goos string) []string {
	t.Helper()
	f, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var data *dwarf.Data
	switch goos {
	case "windows":
		file, parseErr := pe.NewFile(f)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		data, err = file.DWARF()
	case "wasip1", "wasip2", "wasip3", "js":
		file, parseErr := wasm.Parse(f)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		data, err = file.DWARF()
	default:
		file, parseErr := elf.NewFile(f)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		data, err = file.DWARF()
	}
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	reader := data.Reader()
	for {
		entry, err := reader.Next()
		if err != nil {
			t.Fatal(err)
		}
		if entry == nil {
			break
		}
		if entry.Tag != dwarf.TagCompileUnit {
			continue
		}
		lines, err := data.LineReader(entry)
		if err != nil {
			t.Fatal(err)
		}
		if lines == nil {
			continue
		}
		var line dwarf.LineEntry
		for {
			if err := lines.Next(&line); err != nil {
				if err != io.EOF {
					t.Fatal(err)
				}
				break
			}
		}
		for _, file := range lines.Files() {
			if file != nil {
				files = append(files, strings.ReplaceAll(file.Name, "\\", "/"))
			}
		}
	}
	return files
}

func emuCheck(t *testing.T, options compileopts.Options) {
	// Check if the emulator is installed.
	spec, err := compileopts.LoadTarget(&options)
	if err != nil {
		t.Fatal("failed to load target spec:", err)
	}
	if spec.Emulator != "" {
		emulatorCommand, _, _ := strings.Cut(spec.Emulator, " ")
		_, err := exec.LookPath(emulatorCommand)
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				t.Skipf("emulator not installed: %q", emulatorCommand)
			}

			t.Errorf("searching for emulator: %v", err)
			return
		}
	}
}

func optionsFromTarget(target string, sema chan struct{}) compileopts.Options {
	separators := strings.Count(target, "/")
	if (separators == 1 || separators == 2) && !strings.HasSuffix(target, ".json") {
		return optionsFromOSARCH(target, sema)
	}
	return compileopts.Options{
		// GOOS/GOARCH are only used if target == ""
		GOOS:          goenv.Get("GOOS"),
		GOARCH:        goenv.Get("GOARCH"),
		GOARM:         goenv.Get("GOARM"),
		GOMIPS:        goenv.Get("GOMIPS"),
		Target:        target,
		Semaphore:     sema,
		InterpTimeout: 180 * time.Second,
		Debug:         true,
		VerifyIR:      true,
		Opt:           "z",
	}
}

// optionsFromOSARCH returns a set of options based on the "osarch" string. This
// string is in the form of "os/arch/subarch", with the subarch only sometimes
// being necessary. Examples are "darwin/amd64" or "linux/arm/7".
func optionsFromOSARCH(osarch string, sema chan struct{}) compileopts.Options {
	parts := strings.Split(osarch, "/")
	options := compileopts.Options{
		GOOS:          parts[0],
		GOARCH:        parts[1],
		Semaphore:     sema,
		InterpTimeout: 180 * time.Second,
		Debug:         true,
		VerifyIR:      true,
		Opt:           "z",
	}
	switch options.GOARCH {
	case "arm":
		options.GOARM = parts[2]
	case "mips", "mipsle":
		options.GOMIPS = parts[2]
	}
	return options
}

func runTest(name string, options compileopts.Options, t *testing.T, cmdArgs, environmentVars []string) {
	t.Helper()
	runTestWithConfig(name, t, options, cmdArgs, environmentVars)
}

func runTestWithConfig(name string, t *testing.T, options compileopts.Options, cmdArgs, environmentVars []string) {
	t.Helper()
	runProgramTest(name, t, options, cmdArgs, environmentVars, false)
}

// runCrashTest is runTestWithConfig for a program that must exit with an error.
func runCrashTest(name string, t *testing.T, options compileopts.Options) {
	t.Helper()
	runProgramTest(name, t, options, nil, nil, true)
}

func runProgramTest(name string, t *testing.T, options compileopts.Options, cmdArgs, environmentVars []string, wantCrash bool) {
	t.Helper()
	// Get the expected output for this test.
	// Note: not using filepath.Join as it strips the path separator at the end
	// of the path.
	path := TESTDATA + "/" + name
	// Get the expected output for this test.
	expectedOutputPath := path[:len(path)-3] + ".txt"
	pkgName := "./" + path
	if path[len(path)-1] == '/' {
		expectedOutputPath = path + "out.txt"
		options.Directory = path
		pkgName = "."
	}

	config, err := builder.NewConfig(&options)
	if err != nil {
		t.Fatal(err)
	}

	// Build the test binary.
	stdout := &bytes.Buffer{}
	_, err = buildAndRun(pkgName, config, stdout, cmdArgs, environmentVars, 2*time.Minute, func(cmd *exec.Cmd, result *builder.BuildResult) error {
		if config.EmulatorName() == "simavr" {
			// simavr before v1.8 wrote firmware output to stderr and loader logs
			// to stdout, but PR #490 swapped these streams:
			// https://github.com/buserror/simavr/pull/490
			cmd.Stdout = stdout
		}
		err := cmd.Run()
		if !wantCrash {
			return err
		}
		if err == nil {
			return errors.New("program unexpectedly exited successfully")
		}
		// The exit code is -1 when the timeout stops the program.
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() > 0 {
			return nil
		}
		return err
	})
	if err != nil {
		w := &bytes.Buffer{}
		diagnostics.CreateDiagnostics(err).WriteTo(w, "")
		for line := range strings.SplitSeq(strings.TrimRight(w.String(), "\n"), "\n") {
			t.Log(line)
		}
		if stdout.Len() != 0 {
			t.Logf("output:\n%s", stdout.String())
		}
		t.Fail()
		return
	}

	actual := stdout.Bytes()
	if config.EmulatorName() == "simavr" {
		actual = cleanSimAVRTestOutput(actual)
	}
	if config.EmulatorName() == "qemu-system-xtensa" {
		actual = cleanESP32QEMUOutput(actual)
	}
	if name == "testing-verbose.go" {
		// Strip actual time.
		re := regexp.MustCompile(`\([0-9]\.[0-9][0-9]s\)`)
		actual = re.ReplaceAllLiteral(actual, []byte{'(', '0', '.', '0', '0', 's', ')'})
	}

	checkOutput(t, expectedOutputPath, actual)

	if t.Failed() {
		r := bufio.NewReader(bytes.NewReader(actual))
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				break
			}
			t.Log("stdout:", line[:len(line)-1])
		}
		t.Fail()
	}
}

func cleanESP32QEMUOutput(output []byte) []byte {
	entryLine := bytes.Index(output, []byte("\nentry "))
	if entryLine < 0 {
		return output
	}
	entryLineEnd := bytes.IndexByte(output[entryLine+1:], '\n')
	if entryLineEnd < 0 {
		return output
	}
	return output[entryLine+1+entryLineEnd+1:]
}

func cleanSimAVRTestOutput(output []byte) []byte {
	// simavr prints the '\n' that ends a UART line as '.' (simavr/sim/avr_uart.c).
	// simavr 1.6 writes the reset sequence after its own '\n', simavr 1.8 before it.
	output = bytes.ReplaceAll(output, []byte{'.', '\n', 0x1b, '[', '0', 'm'}, []byte{'\n'})
	output = bytes.ReplaceAll(output, []byte{'.', 0x1b, '[', '0', 'm', '\n'}, []byte{'\n'})
	output = bytes.ReplaceAll(output, []byte{0x1b, '[', '3', '2', 'm'}, nil)
	output = bytes.ReplaceAll(output, []byte{0x1b, '[', '0', 'm'}, nil)

	var cleaned []byte
	for _, line := range bytes.SplitAfter(output, []byte{'\n'}) {
		trimmedLine := bytes.TrimRight(line, "\r\n")
		if simavrLoadTextLogPattern.Match(trimmedLine) || simavrLoadBytesLogPattern.Match(trimmedLine) {
			continue
		}
		cleaned = append(cleaned, line...)
	}
	return cleaned
}

var (
	simavrLoadTextLogPattern  = regexp.MustCompile(`^Loaded [0-9]+ \.[A-Za-z0-9_]+( at address 0x[0-9a-fA-F]+)?$`)
	simavrLoadBytesLogPattern = regexp.MustCompile(`^Loaded [0-9]+ bytes of [A-Za-z]+ data at (0x)?[0-9a-fA-F]+$`)
)

// Check whether the output of a test equals the expected output.
func checkOutput(t *testing.T, filename string, actual []byte) {
	t.Helper()
	expectedOutput, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal("could not read output file:", err)
	}
	checkOutputData(t, expectedOutput, actual)
}

func checkOutputData(t *testing.T, expectedOutput, actual []byte) {
	t.Helper()
	actual = bytes.ReplaceAll(actual, []byte("\r\n"), []byte("\n"))

	if !bytes.Equal(actual, expectedOutput) {
		t.Errorf("output did not match (expected %d bytes, got %d bytes):", len(expectedOutput), len(actual))
		t.Error(string(diff.Diff("expected", expectedOutput, "actual", actual)))
	}
}

func ioLogger(t *testing.T, wg *sync.WaitGroup) io.WriteCloser {
	r, w := io.Pipe()
	wg.Go(func() {
		defer r.Close()

		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			t.Log(scanner.Text())
		}
	})

	return w
}

// This TestMain is necessary because TinyGo may also be invoked to run certain
// LLVM tools in a separate process. Not capturing these invocations would lead
// to recursive tests.
func TestMain(m *testing.M) {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "clang", "ld.lld", "wasm-ld":
			// Invoke a specific tool.
			err := builder.RunTool(os.Args[1], os.Args[2:]...)
			if err != nil {
				// The tool should have printed an error message already.
				// Don't print another error message here.
				os.Exit(1)
			}
			os.Exit(0)
		case "test-main":
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
			main()
			os.Exit(0)
		}
	}

	// make test sets these to build TinyGo against the host LLVM.
	for _, name := range []string{"CGO_CPPFLAGS", "CGO_CFLAGS", "CGO_CXXFLAGS"} {
		os.Unsetenv(name)
	}

	// Run normal tests.
	os.Exit(m.Run())
}

func TestInitAllDWARF(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("test reads ELF DWARF")
	}

	program := buildProgram(t, "testdata/init.go", optionsFromTarget("", sema))
	f, err := elf.Open(program)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	r := d.Reader()
	for {
		entry, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if entry == nil {
			t.Fatal("no DWARF subprogram for runtime.initAll")
		}
		if entry.Tag == dwarf.TagSubprogram && entry.Val(dwarf.AttrName) == "runtime.initAll" {
			return
		}
	}
}

// TestStackScan checks that the GC keeps what the live part of a paused
// goroutine stack references, and that the precise GC ignores dead frames.
func TestStackScan(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"", "cortex-m-qemu", "riscv-qemu"} {
		if *testTarget != "" && target != *testTarget {
			continue
		}
		if target != "" && testing.Short() {
			continue
		}
		if target == "" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			continue
		}
		for _, gc := range []string{"precise", "conservative"} {
			t.Run(target+"/"+gc, func(t *testing.T) {
				t.Parallel()
				options := optionsFromTarget(target, sema)
				options.GC = gc
				options.Tags = append(options.Tags, "runtime_asserts")
				if target == "" {
					options.Scheduler = "tasks"
				}
				runTest("stackscan/", options, t, nil, nil)
			})
		}
	}
}

func TestRetiredStack(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"", "riscv-qemu"} {
		if *testTarget != "" && target != *testTarget {
			continue
		}
		if target == "riscv-qemu" && testing.Short() {
			continue
		}
		if target == "" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			continue
		}
		for _, gc := range []string{"precise", "conservative"} {
			t.Run(target+"/"+gc, func(t *testing.T) {
				t.Parallel()
				options := optionsFromTarget(target, sema)
				options.GC = gc
				options.Tags = append(options.Tags, "runtime_asserts")
				if target == "" {
					options.Scheduler = "tasks"
				}
				runTest("retiredstack/", options, t, nil, nil)
			})
		}
	}
}
