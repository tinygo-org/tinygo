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

// Check that constants count as RAM on AVR, where .data contains .rodata.
func TestSizeAVRConstants(t *testing.T) {
	t.Parallel()
	result := buildBinary(t, "arduino", "examples/serial", false)
	sizes, err := loadProgramSize(result.Executable, result.PackagePathMap)
	if err != nil {
		t.Fatal("could not read program size:", err)
	}
	file, err := elf.Open(result.Executable)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data := file.Section(".data")
	if data == nil || data.Size == 0 || data.Flags&elf.SHF_WRITE != 0 {
		t.Fatal("expected a read-only .data section")
	}
	if sizes.Data != data.Size {
		t.Errorf("data size is %d, expected the .data size %d", sizes.Data, data.Size)
	}
}

// nobitsSection is one allocated section in the synthetic size fixture.
type nobitsSection struct {
	name  string
	flags elf.SectionFlag
	typ   elf.SectionType
	addr  uint64
	size  uint64
	align uint64
}

// writeNOBITSFixture writes a little-endian ELF64 relocatable file.
// loadProgramSize reads its section headers and does not need DWARF or a
// section body, so SHT_NOBITS and SHT_PROGBITS sections have no file contents.
func writeNOBITSFixture(path string, sections []nobitsSection) error {
	const (
		ehsize    = 64
		shentsize = 64
	)
	var names strings.Builder
	names.WriteByte(0)
	nameOf := make([]int, len(sections))
	for i, s := range sections {
		nameOf[i] = names.Len()
		names.WriteString(s.name)
		names.WriteByte(0)
	}
	shstrName := names.Len()
	names.WriteString(".shstrtab")
	names.WriteByte(0)
	shstr := []byte(names.String())

	const shstrOff = ehsize
	shoff := shstrOff + len(shstr)
	pad := (8 - shoff%8) % 8
	shstr = append(shstr, make([]byte, pad)...)
	shoff += pad

	// Null section, the fixture sections, then .shstrtab.
	nSections := len(sections) + 2

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	hdr := make([]byte, ehsize)
	copy(hdr, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(hdr[16:], uint16(elf.ET_REL))
	binary.LittleEndian.PutUint16(hdr[18:], uint16(elf.EM_RISCV))
	binary.LittleEndian.PutUint32(hdr[20:], 1)
	binary.LittleEndian.PutUint64(hdr[40:], uint64(shoff))
	binary.LittleEndian.PutUint16(hdr[52:], ehsize)
	binary.LittleEndian.PutUint16(hdr[58:], shentsize)
	binary.LittleEndian.PutUint16(hdr[60:], uint16(nSections))
	binary.LittleEndian.PutUint16(hdr[62:], uint16(nSections-1))
	if _, err := f.Write(hdr); err != nil {
		return err
	}
	if _, err := f.Write(shstr); err != nil {
		return err
	}

	writeShdr := func(name uint32, typ elf.SectionType, flags elf.SectionFlag, addr, off, size, align uint64) error {
		sh := make([]byte, shentsize)
		binary.LittleEndian.PutUint32(sh[0:], name)
		binary.LittleEndian.PutUint32(sh[4:], uint32(typ))
		binary.LittleEndian.PutUint64(sh[8:], uint64(flags))
		binary.LittleEndian.PutUint64(sh[16:], addr)
		binary.LittleEndian.PutUint64(sh[24:], off)
		binary.LittleEndian.PutUint64(sh[32:], size)
		binary.LittleEndian.PutUint64(sh[48:], align)
		_, err := f.Write(sh)
		return err
	}
	if err := writeShdr(0, elf.SHT_NULL, 0, 0, 0, 0, 0); err != nil {
		return err
	}
	for i, s := range sections {
		if err := writeShdr(uint32(nameOf[i]), s.typ, s.flags, s.addr, 0, s.size, s.align); err != nil {
			return err
		}
	}
	return writeShdr(uint32(shstrName), elf.SHT_STRTAB, 0, 0, shstrOff, uint64(len(names.String())), 1)
}

func TestSizeExcludesWritablePlaceholderSections(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "placeholder.elf")
	err := writeNOBITSFixture(path, []nobitsSection{
		{name: ".bss", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_NOBITS, addr: 0x3fc80000, size: 100, align: 8},
		{name: ".stack", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_NOBITS, addr: 0x3fc90000, size: 2048, align: 16},
		// Writable only because lld copied SHF_WRITE from the previous section.
		{name: ".iram_dummy", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_NOBITS, addr: 0x40380000, size: 4192, align: 4},
		{name: ".flash_dummy", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_NOBITS, addr: 0x40000000, size: 65536, align: 4},
		{name: ".psram", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_NOBITS, addr: 0x3c000000, size: 8 << 20, align: 4},
		// Non-writable placeholders were already excluded.
		{name: ".irom_dummy", flags: elf.SHF_ALLOC, typ: elf.SHT_NOBITS, addr: 0x3c100000, size: 1024, align: 4},
		{name: ".data", flags: elf.SHF_ALLOC | elf.SHF_WRITE, typ: elf.SHT_PROGBITS, addr: 0x3fc81000, size: 16, align: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Confirm the fixture actually has SHF_WRITE on the placeholders, which is
	// the condition that used to make them count as RAM.
	file, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".iram_dummy", ".flash_dummy"} {
		s := file.Section(name)
		if s == nil || s.Flags&elf.SHF_WRITE == 0 || s.Type != elf.SHT_NOBITS {
			file.Close()
			t.Fatalf("%s is not a writable SHT_NOBITS section", name)
		}
	}
	file.Close()

	sizes, err := loadProgramSize(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sizes.BSS != 100+2048 {
		t.Errorf("bss = %d, want %d (.bss + .stack only)", sizes.BSS, 100+2048)
	}
	if sizes.Data != 16 {
		t.Errorf("data = %d, want 16", sizes.Data)
	}
	if sizes.RAM() != 100+2048+16 {
		t.Errorf("ram = %d, want %d", sizes.RAM(), 100+2048+16)
	}
}
