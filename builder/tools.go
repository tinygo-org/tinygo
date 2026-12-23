package builder

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"tinygo.org/x/go-llvm"
)

func appendCacheStableCFlags(flags []string) []string {
	return append(flags, "-fdebug-compilation-dir=.")
}

type fileStamp struct {
	path     string
	resolved string
	size     int64
	modTime  int64
}

func statFileStamp(path string) (fileStamp, error) {
	resolved := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		resolved = r
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{
		path:     path,
		resolved: resolved,
		size:     info.Size(),
		modTime:  info.ModTime().UnixNano(),
	}, nil
}

func fileStampsCurrent(stamps []fileStamp) bool {
	if len(stamps) == 0 {
		return false
	}
	for _, s := range stamps {
		cur, err := statFileStamp(s.path)
		if err != nil || cur != s {
			return false
		}
	}
	return true
}

type clangCompilerInfo struct {
	path        string
	id          string
	resourceDir string
	stamps      []fileStamp
}

var (
	clangCompilerMu    sync.Mutex
	cachedClangInfo    *clangCompilerInfo
	cachedClangBuiltin bool
)

func getClangCompilerInfo() (*clangCompilerInfo, error) {
	clangCompilerMu.Lock()
	defer clangCompilerMu.Unlock()

	if cachedClangInfo != nil && cachedClangBuiltin == hasBuiltinTools && fileStampsCurrent(cachedClangInfo.stamps) {
		return cachedClangInfo, nil
	}

	info, err := loadClangCompilerInfo()
	if err != nil {
		return nil, err
	}
	cachedClangInfo = info
	cachedClangBuiltin = hasBuiltinTools
	return info, nil
}

func loadClangCompilerInfo() (*clangCompilerInfo, error) {
	if hasBuiltinTools {
		path, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("failed to identify builtin clang: %w", err)
		}
		buildID, err := ReadBuildID()
		if err != nil {
			return nil, fmt.Errorf("failed to identify builtin clang: %w", err)
		}
		var stamps []fileStamp
		if st, err := statFileStamp(path); err == nil {
			stamps = append(stamps, st)
		}
		return &clangCompilerInfo{
			path:   path,
			id:     fmt.Sprintf("builtin clang llvm %s\n%x", llvm.Version, buildID),
			stamps: stamps,
		}, nil
	}

	name, err := LookupCommand("clang")
	if err != nil {
		return nil, err
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, err
	}
	return fingerprintExternalClang(path)
}

func fingerprintExternalClang(path string) (*clangCompilerInfo, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	versionCmd := exec.Command(path, "--version")
	versionCmd.Env = []string{}
	versionOut, err := versionCmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to identify clang: %w", err)
	}
	resourceCmd := exec.Command(path, "-print-resource-dir")
	resourceCmd.Env = []string{}
	resourceOut, err := resourceCmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to find clang resource directory: %w: %s", err, resourceOut)
	}
	resourceDir := strings.TrimSpace(string(resourceOut))
	if resourceDir == "" {
		return nil, fmt.Errorf("clang returned an empty resource directory")
	}
	resourceDir, err = filepath.Abs(resourceDir)
	if err != nil {
		return nil, err
	}

	st, err := statFileStamp(path)
	if err != nil {
		return nil, err
	}
	hash, err := hashFile(st.resolved)
	if err != nil {
		return nil, err
	}

	return &clangCompilerInfo{
		path:        path,
		id:          strings.TrimSpace(string(versionOut)) + "\n" + filepath.Base(st.resolved) + ":" + hash,
		resourceDir: resourceDir,
		stamps:      []fileStamp{st},
	}, nil
}

func clangCompilerIdentity() (string, error) {
	info, err := getClangCompilerInfo()
	if err != nil {
		return "", err
	}
	return info.id, nil
}

func clangCompilerResourceDirectory() (string, error) {
	info, err := getClangCompilerInfo()
	if err != nil {
		return "", err
	}
	return info.resourceDir, nil
}

func clangIncludePaths(flags []string) ([]string, error) {
	args := append([]string(nil), flags...)
	args = append(args, "-E", "-v", "-Qunused-arguments", "-x", "c", "-", "-o", os.DevNull)
	cmd, err := cCompilerCommand(args...)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("failed to find clang include directories: %w: %s", err, output.String())
	}
	var paths []string
	inSearchList := false
	for line := range strings.SplitSeq(output.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "#include <...> search starts here:" {
			inSearchList = true
			continue
		}
		if !inSearchList {
			continue
		}
		if line == "End of search list." {
			return paths, nil
		}
		paths = append(paths, strings.TrimSuffix(line, " (framework directory)"))
	}
	return nil, fmt.Errorf("clang did not report its include search list: %s", output.String())
}

// runCCompiler invokes a C compiler with the given arguments.
func runCCompiler(flags ...string) error {
	cmd, err := cCompilerCommand(flags...)
	if err != nil {
		return err
	}
	return cmd.Run()
}

func cCompilerCommand(flags ...string) (*exec.Cmd, error) {
	info, err := getClangCompilerInfo()
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if hasBuiltinTools {
		cmd = exec.Command(info.path, append([]string{"clang"}, flags...)...)
	} else {
		cmd = exec.Command(info.path, flags...)
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Make sure the command doesn't use any environmental variables.
	// Most importantly, it should not use C_INCLUDE_PATH and the like.
	cmd.Env = []string{}

	// Let some environment variables through. One important one is the
	// temporary directory, especially on Windows it looks like Clang breaks if
	// the temporary directory has not been set.
	// See: https://github.com/tinygo-org/tinygo/issues/4557
	// Also see: https://github.com/llvm/llvm-project/blob/release/18.x/llvm/lib/Support/Unix/Path.inc#L1435
	for _, env := range os.Environ() {
		// We could parse the key and look it up in a map, but since there are
		// only a few keys iterating through them is easier and maybe even
		// faster.
		for _, prefix := range []string{"TMPDIR=", "TMP=", "TEMP=", "TEMPDIR="} {
			if strings.HasPrefix(env, prefix) {
				cmd.Env = append(cmd.Env, env)
				break
			}
		}
	}

	return cmd, nil
}

// link invokes a linker with the given name and flags.
func link(linker string, flags []string, env ...string) error {
	// We only support LLD.
	if linker != "ld.lld" && linker != "wasm-ld" {
		return fmt.Errorf("unexpected: linker %s should be ld.lld or wasm-ld", linker)
	}

	var cmd *exec.Cmd
	if hasBuiltinTools {
		cmd = exec.Command(os.Args[0], append([]string{linker}, flags...)...)
	} else {
		name, err := LookupCommand(linker)
		if err != nil {
			return err
		}
		cmd = exec.Command(name, flags...)
	}
	var buf bytes.Buffer
	cmd.Stdout = os.Stdout
	cmd.Stderr = &buf
	cmd.Env = append(os.Environ(), env...)
	err := cmd.Run()
	if err != nil {
		if buf.Len() == 0 {
			// The linker failed but there was no output.
			// Therefore, show some output anyway.
			return fmt.Errorf("failed to run linker: %w", err)
		}
		return parseLLDErrors(buf.String())
	}
	return nil
}

// Split LLD errors into individual erros (including errors that continue on the
// next line, using a ">>>" prefix). If possible, replace the raw errors with a
// more user-friendly version (and one that's more in a Go style).
func parseLLDErrors(text string) error {
	// Split linker output in separate error messages.
	lines := strings.Split(text, "\n")
	var errorLines []string // one or more line (belonging to a single error) per line
	for _, line := range lines {
		line = strings.TrimRight(line, "\r") // needed for Windows
		if len(errorLines) != 0 && strings.HasPrefix(line, ">>> ") {
			errorLines[len(errorLines)-1] += "\n" + line
			continue
		}
		if line == "" {
			continue
		}
		errorLines = append(errorLines, line)
	}

	// Parse error messages.
	var linkErrors []error
	var flashOverflow, ramOverflow uint64
	for _, message := range errorLines {
		parsedError := false

		// Check for undefined symbols.
		// This can happen in some cases like with CGo and //go:linkname tricker.
		if matches := regexp.MustCompile(`^ld.lld(-[0-9]+)?: error: undefined symbol: (.*)\n`).FindStringSubmatch(message); matches != nil {
			symbolName := matches[2]
			for line := range strings.SplitSeq(message, "\n") {
				matches := regexp.MustCompile(`referenced by .* \(((.*):([0-9]+))\)`).FindStringSubmatch(line)
				if matches != nil {
					parsedError = true
					line, _ := strconv.Atoi(matches[3])
					msg := "linker could not find symbol " + symbolName
					switch symbolName {
					case "runtime.alloc":
						msg = "object allocated on the heap with -gc=none"
					case "runtime.alloc_noheap":
						msg = "object allocated on the heap in //go:noheap function"
					}
					linkErrors = append(linkErrors, scanner.Error{
						Pos: token.Position{
							Filename: matches[2],
							Line:     line,
						},
						Msg: msg,
					})
				}
			}
		}

		// Check for flash/RAM overflow.
		if matches := regexp.MustCompile(`^ld.lld(-[0-9]+)?: error: section '(.*?)' will not fit in region '(.*?)': overflowed by ([0-9]+) bytes$`).FindStringSubmatch(message); matches != nil {
			region := matches[3]
			n, err := strconv.ParseUint(matches[4], 10, 64)
			if err != nil {
				// Should not happen at all (unless it overflows an uint64 for some reason).
				continue
			}

			// Check which area overflowed.
			// Some chips use differently named memory areas, but these are by
			// far the most common.
			switch region {
			case "FLASH_TEXT":
				if n > flashOverflow {
					flashOverflow = n
				}
				parsedError = true
			case "RAM":
				if n > ramOverflow {
					ramOverflow = n
				}
				parsedError = true
			}
		}

		// If we couldn't parse the linker error: show the error as-is to
		// the user.
		if !parsedError {
			linkErrors = append(linkErrors, LinkerError{message})
		}
	}

	if flashOverflow > 0 {
		linkErrors = append(linkErrors, LinkerError{
			Msg: fmt.Sprintf("program too large for this chip (flash overflowed by %d bytes)\n\toptimization guide: https://tinygo.org/docs/guides/optimizing-binaries/", flashOverflow),
		})
	}
	if ramOverflow > 0 {
		linkErrors = append(linkErrors, LinkerError{
			Msg: fmt.Sprintf("program uses too much static RAM on this chip (RAM overflowed by %d bytes)", ramOverflow),
		})
	}

	return newMultiError(linkErrors, "")
}

// LLD linker error that could not be parsed or doesn't refer to a source
// location.
type LinkerError struct {
	Msg string
}

func (e LinkerError) Error() string {
	return e.Msg
}

// HasBuiltinTools reports whether clang and lld are linked into TinyGo.
func HasBuiltinTools() bool {
	return hasBuiltinTools
}
