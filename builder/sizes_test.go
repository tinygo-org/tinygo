package builder

import (
	"debug/elf"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
	"github.com/tinygo-org/tinygo/interp"
)

var sema = make(chan struct{}, runtime.NumCPU())

func TestTrimPathPackageSize(t *testing.T) {
	root := goenv.Get("TINYGOROOT")
	packages := map[string]string{
		filepath.FromSlash("example.com/main"):                         "main",
		filepath.FromSlash("example.com/dependency@v1.2.3/subpackage"): "example.com/dependency/subpackage",
		filepath.Join(root, "src", "runtime"):                          "runtime",
	}
	for _, tc := range []struct{ path, pkg, file string }{
		{"example.com/main/main.go", "main", "main.go"},
		{"/_/example.com/main/main.c", "main", "main.c"},
		{"//_/_/example.com/main/main.c", "main", "main.c"},
		{"/_/example.com/dependency@v1.2.3/subpackage/dependency.c", "example.com/dependency/subpackage", "dependency.c"},
		{"/_/github.com/tinygo-org/tinygo/src/runtime/runtime_unix.c", "runtime", "runtime_unix.c"},
		{"/_/github.com/tinygo-org/tinygo/lib/musl/src/stdio/puts.c", "C musl", filepath.FromSlash("src/stdio/puts.c")},
		{"//_/_/github.com/tinygo-org/tinygo/lib/bdwgc/alloc.c", "C bdwgc", "alloc.c"},
	} {
		pkg, file := findPackagePath(filepath.FromSlash(tc.path), packages)
		if pkg != tc.pkg || file != tc.file {
			t.Errorf("findPackagePath(%q) = %q, %q; want %q, %q", tc.path, pkg, file, tc.pkg, tc.file)
		}
	}
}

// Check that the -size=full flag attributes binary size to the correct package.
// These two cases cover both file formats and both path modes.
func TestSizeFull(t *testing.T) {
	tests := []struct {
		target   string
		trimPath bool
	}{
		{"microbit", true},
		{"wasip1", false},
	}

	libMatch := regexp.MustCompile(`^C [a-z -]+$`) // example: "C interrupt vector"
	root := goenv.Get("TINYGOROOT")

	for _, test := range tests {
		t.Run(fmt.Sprintf("%s/trimpath=%v", test.target, test.trimPath), func(t *testing.T) {
			t.Parallel()

			// Build the binary.
			result := buildBinary(t, test.target, "examples/serial", test.trimPath)

			// Check whether the binary doesn't contain any unexpected package
			// names.
			sizes, err := loadProgramSize(result.Executable, result.PackagePathMap)
			if err != nil {
				t.Fatal("could not read program size:", err)
			}
			for _, pkg := range sizes.sortedPackageNames() {
				if pkg == "(padding)" || pkg == "(unknown)" || pkg == "Go types" {
					// TODO: correctly attribute all unknown binary size.
					continue
				}
				if libMatch.MatchString(pkg) {
					continue
				}
				if isSizePackagePath(pkg, root, test.trimPath) {
					continue
				}
				t.Error("unexpected package name in size output:", pkg)
			}
		})
	}
}

// Check that sizes can be read from a 32-bit Windows binary, which has a
// PE32 optional header instead of a PE32+ one. The binary is built without
// DWARF so that only the PE section reading is tested.
func TestSizeWindows386(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte("package main\n\nfunc main() {}\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "main.exe")
	cmd := exec.Command(filepath.Join(goenv.Get("GOROOT"), "bin", "go"), "build", "-ldflags=-w", "-o", exe, src)
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=386", "CGO_ENABLED=0", "GOFLAGS=")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("could not build windows/386 binary: %v\n%s", err, output)
	}

	sizes, err := loadProgramSize(exe, map[string]string{})
	if err != nil {
		t.Fatal("could not read program size:", err)
	}

	file, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, ok := file.OptionalHeader.(*pe.OptionalHeader32); !ok {
		t.Fatalf("expected a PE32 file, got optional header %T", file.OptionalHeader)
	}
	text := file.Section(".text")
	if text == nil {
		t.Fatal("no .text section")
	}
	if sizes.Code != uint64(text.VirtualSize) {
		t.Errorf("code size is %d, expected the .text size %d", sizes.Code, text.VirtualSize)
	}
}

var sizePackagePathMatch = regexp.MustCompile(`^[a-z/]+$`)

func isSizePackagePath(pkg, root string, trimPath bool) bool {
	if filepath.IsAbs(pkg) {
		if trimPath {
			return false
		}
		rel, err := filepath.Rel(root, pkg)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return sizePackagePathMatch.MatchString(pkg)
}

func TestSizePackagePath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "TinyGo Root")
	lowercaseRoot := filepath.Join(filepath.VolumeName(root)+string(filepath.Separator), "home", "runner", "work", "tinygo", "tinygo")
	tests := []struct {
		name      string
		root      string
		pkg       string
		untrimmed bool
		trimmed   bool
	}{
		{"package", root, "internal/task", true, true},
		{"empty package", root, "", false, false},
		{"uppercase package", root, "Internal/task", false, false},
		{"package with spaces", root, "internal/task name", false, false},
		{"native root", root, root, true, false},
		{"native inside root", root, filepath.Join(root, "lib", "nrfx", "mdk"), true, false},
		{"native uppercase and spaces", root, filepath.Join(root, "lib", "Vendor SDK", "mdk"), true, false},
		{"native outside root", root, filepath.Join(filepath.Dir(root), "outside", "lib", "nrfx", "mdk"), false, false},
		{"native parent", root, filepath.Dir(root), false, false},
		{"native sibling prefix", root, filepath.Join(root+"other", "lib", "nrfx", "mdk"), false, false},
		{"native dot prefix inside root", root, filepath.Join(root, "..vendor", "mdk"), true, false},
		{"lowercase root", lowercaseRoot, lowercaseRoot, true, false},
		{"lowercase inside root", lowercaseRoot, filepath.Join(lowercaseRoot, "lib", "nrfx", "mdk"), true, false},
		{"lowercase outside root", lowercaseRoot, filepath.Join(filepath.Dir(lowercaseRoot), "other", "lib", "nrfx", "mdk"), false, false},
		{"lowercase parent", lowercaseRoot, filepath.Dir(lowercaseRoot), false, false},
		{"lowercase sibling prefix", lowercaseRoot, filepath.Join(lowercaseRoot+"other", "lib", "nrfx", "mdk"), false, false},
	}
	for _, test := range tests {
		for _, trimPath := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/trimpath=%v", test.name, trimPath), func(t *testing.T) {
				want := test.untrimmed
				if trimPath {
					want = test.trimmed
				}
				if got := isSizePackagePath(test.pkg, test.root, trimPath); got != want {
					t.Errorf("isSizePackagePath(%q, %q, %v) = %v; want %v", test.pkg, test.root, trimPath, got, want)
				}
			})
		}
	}
}

func buildBinary(t *testing.T, targetString, pkgName string, trimPath bool) *BuildResult {
	t.Helper()
	result, err := buildBinaryInDir(targetString, pkgName, "z", t.TempDir(), trimPath)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func buildBinaryInDir(targetString, pkgName, opt, tmpdir string, trimPath bool) (*BuildResult, error) {
	options := compileopts.Options{
		Target:                  targetString,
		Opt:                     opt,
		Semaphore:               sema,
		InterpTimeout:           60 * time.Second,
		InterpMaxLoopIterations: interp.DefaultMaxInterpBlockEntries,
		Debug:                   true,
		VerifyIR:                true,
		TrimPath:                trimPath,
		// The GOROOT string is stored in data, so its length must not depend on the host.
		GlobalValues: map[string]map[string]string{"runtime": {"goroot": "/usr/local/go"}},
	}
	target, err := compileopts.LoadTarget(&options)
	if err != nil {
		return nil, fmt.Errorf("could not load target: %w", err)
	}
	config := &compileopts.Config{
		Options: &options,
		Target:  target,
	}
	result, err := Build(pkgName, "", tmpdir, config)
	if err != nil {
		return nil, fmt.Errorf("could not build: %w", err)
	}
	return result, nil
}

// TestSizeAVRDataWithoutWriteFlag checks that a read-only .data section in RAM
// (as produced by targets/avr.ld, which puts .rodata into .data) is counted in
// RAM even when the linker clears SHF_WRITE on .data.
func TestSizeAVRDataWithoutWriteFlag(t *testing.T) {
	t.Parallel()

	// Minimal ELF64 with .text (code), .stack (RAM), .data (in RAM, no SHF_WRITE)
	// and .bss (RAM). Built by hand so the test needs no AVR toolchain.
	const shstr = ".shstrtab\x00.symtab\x00.strtab\x00.text\x00.stack\x00.data\x00.bss\x00"
	symtabName := len(".shstrtab\x00")
	strtabName := symtabName + len(".symtab\x00")
	textName := strtabName + len(".strtab\x00")
	stackName := textName + len(".text\x00")
	dataName := stackName + len(".stack\x00")
	bssName := dataName + len(".data\x00")

	var buf [0x1000]byte
	b := buf[:]
	copy(b[0x100:], shstr)
	b[0], b[1], b[2], b[3] = 0x7f, 'E', 'L', 'F'
	b[4], b[5], b[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(b[16:], 2)        // ET_EXEC
	binary.LittleEndian.PutUint16(b[18:], 0x3e)     // EM_X86_64
	binary.LittleEndian.PutUint32(b[20:], 1)        // EV_CURRENT
	binary.LittleEndian.PutUint64(b[24:], 0x400000) // entry
	binary.LittleEndian.PutUint64(b[40:], 0x200)    // section header offset
	binary.LittleEndian.PutUint16(b[52:], 64)       // ELF header size
	binary.LittleEndian.PutUint16(b[58:], 64)       // section header entry size
	binary.LittleEndian.PutUint16(b[60:], 8)        // 8 sections
	binary.LittleEndian.PutUint16(b[62:], 1)        // .shstrtab index

	sh := func(off int, name int, typ uint32, flags, addr, size uint64, link uint32) {
		s := b[0x200+off*64 : 0x200+(off+1)*64]
		binary.LittleEndian.PutUint32(s[0:], uint32(name))
		binary.LittleEndian.PutUint32(s[4:], typ)
		binary.LittleEndian.PutUint64(s[8:], flags)
		binary.LittleEndian.PutUint64(s[16:], addr)
		binary.LittleEndian.PutUint64(s[24:], 0x100)
		binary.LittleEndian.PutUint64(s[32:], size)
		binary.LittleEndian.PutUint32(s[40:], link)
		binary.LittleEndian.PutUint64(s[48:], 1)
	}
	sh(0, 0, 0, 0, 0, 0, 0)
	sh(1, 1, uint32(elf.SHT_STRTAB), 0, 0, uint64(len(shstr)), 0)
	sh(2, symtabName, uint32(elf.SHT_SYMTAB), 0, 0, 24, 3)
	sh(3, strtabName, uint32(elf.SHT_STRTAB), 0, 0, 1, 0)
	sh(4, textName, uint32(elf.SHT_PROGBITS), uint64(elf.SHF_ALLOC|elf.SHF_EXECINSTR), 0, 924, 0)
	sh(5, stackName, uint32(elf.SHT_NOBITS), uint64(elf.SHF_ALLOC), 0x800100, 512, 0)
	sh(6, dataName, uint32(elf.SHT_PROGBITS), uint64(elf.SHF_ALLOC), 0x800300, 12, 0)
	sh(7, bssName, uint32(elf.SHT_NOBITS), uint64(elf.SHF_ALLOC|elf.SHF_WRITE), 0x80030c, 48, 0)

	path := filepath.Join(t.TempDir(), "avr.elf")
	if err := os.WriteFile(path, b[:], 0o666); err != nil {
		t.Fatal(err)
	}
	sizes, err := loadProgramSize(path, map[string]string{})
	if err != nil {
		t.Fatal("could not read program size:", err)
	}
	if sizes.Data != 12 || sizes.BSS != 48 || sizes.RAM() != 60 {
		t.Errorf("got data=%d bss=%d RAM=%d, want data=12 bss=48 RAM=60", sizes.Data, sizes.BSS, sizes.RAM())
	}
}
