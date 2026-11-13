package cgo

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

// Pass -update to go test to update the output of the test files.
var flagUpdate = flag.Bool("update", false, "Update images based on test output.")

// normalizeResult normalizes Go source code that comes out of tests across
// platforms and Go versions.
func normalizeResult(t *testing.T, result string) string {
	// This changed to 'undefined:', in Go 1.20.
	result = strings.ReplaceAll(result, ": undeclared name:", ": undefined:")
	// Go 1.20 added a bit more detail
	result = regexp.MustCompile(`(unknown field z in struct literal).*`).ReplaceAllString(result, "$1")

	return result
}

func TestCGo(t *testing.T) {
	var cflags = []string{"--target=armv6m-unknown-unknown-eabi"}

	for _, name := range []string{
		"basic",
		"errors",
		"types",
		"symbols",
		"flags",
		"const",
	} {
		t.Run(name, func(t *testing.T) {
			// Read the AST in memory.
			path := filepath.Join("testdata", name+".go")
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				t.Fatal("could not parse Go source file:", err)
			}

			// Process the AST with CGo.
			cgoFiles, _, _, _, _, _, cgoErrors := Process([]*ast.File{f}, "testdata", "main", fset, cflags, Flags{}, "linux", "arm", nil)

			// Check the AST for type errors.
			var typecheckErrors []error
			config := types.Config{
				Error: func(err error) {
					typecheckErrors = append(typecheckErrors, err)
				},
				Importer: newSimpleImporter(),
				Sizes:    types.SizesFor("gccgo", "arm"),
			}
			_, err = config.Check("", fset, append([]*ast.File{f}, cgoFiles...), nil)
			if err != nil && len(typecheckErrors) == 0 {
				// Only report errors when no type errors are found (an
				// unexpected condition).
				t.Error(err)
			}

			// Store the (formatted) output in a buffer. Format it, so it
			// becomes easier to read (and will hopefully change less with CGo
			// changes).
			buf := &bytes.Buffer{}
			if len(cgoErrors) != 0 {
				buf.WriteString("// CGo errors:\n")
				for _, err := range cgoErrors {
					buf.WriteString(formatDiagnostic(err))
				}
				buf.WriteString("\n")
			}
			if len(typecheckErrors) != 0 {
				buf.WriteString("// Type checking errors after CGo processing:\n")
				for _, err := range typecheckErrors {
					buf.WriteString(formatDiagnostic(err))
				}
				buf.WriteString("\n")
			}
			err = format.Node(buf, fset, cgoFiles[0])
			if err != nil {
				t.Errorf("could not write out CGo AST: %v", err)
			}
			actual := normalizeResult(t, buf.String())

			// Read the file with the expected output, to compare against.
			outfile := filepath.Join("testdata", name+".out.go")
			expectedBytes, err := os.ReadFile(outfile)
			if err != nil {
				t.Fatalf("could not read expected output: %v", err)
			}
			expected := string(expectedBytes)

			// Check whether the output is as expected.
			if expected != actual {
				// It is not. Test failed.
				if *flagUpdate {
					// Update the file with the expected data.
					err := os.WriteFile(outfile, []byte(actual), 0666)
					if err != nil {
						t.Error("could not write updated output file:", err)
					}
					return
				}
				t.Errorf("output did not match:\n%s", actual)
			}
		})
	}
}

func TestCGoPragmas(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "testdata/symbols.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	files, _, _, _, _, _, errs := Process([]*ast.File{f}, "testdata", "main", fset, []string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "_Cgo_variadicNoescape" {
				continue
			}
			if fn.Body != nil {
				t.Error("generated C function has a body")
			}
			if fn.Doc == nil {
				t.Fatal("generated C function has no pragma comments")
			}
			var pragmas []string
			for _, comment := range fn.Doc.List {
				if strings.HasPrefix(comment.Text, "//go:") {
					pragmas = append(pragmas, comment.Text)
				}
			}
			if len(pragmas) != 2 || pragmas[0] != "//go:variadic" || pragmas[1] != "//go:noescape" {
				t.Errorf("expected separate variadic and noescape comments, got %q", pragmas)
			}
			return
		}
	}
	t.Fatal("missing generated variadicNoescape declaration")
}

// A macro that is defined in one file and is not valid C in another must
// report the parse error instead of crashing.
func TestCGoMacroParseErrorInSecondFile(t *testing.T) {
	fset := token.NewFileSet()
	var files []*ast.File
	for i, macro := range []string{"1", "1 +"} {
		src := fmt.Sprintf("package main\n\n/*\n#define VALUE %s\n*/\nimport \"C\"\n\nconst c%d = C.VALUE\n", macro, i)
		f, err := parser.ParseFile(fset, fmt.Sprintf("file%d.go", i), src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	_, _, _, _, _, _, errs := Process(files, "testdata", "main", fset, []string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil)
	if len(errs) != 1 || errs[0].Error() != "file1.go:4:18: empty constant" {
		t.Errorf("expected the parse error in file1.go, got %v", errs)
	}
}

func TestStandardHeaderTypes(t *testing.T) {
	const source = `package main
/*
#include <stddef.h>
typedef size_t count_t;
typedef __typeof__(sizeof(0)) expr_size_t;
typedef __typeof__((char *)0 - (char *)0) expr_ptrdiff_t;
expr_size_t byte_count(count_t n);
size_t strlen(const char *s);
*/
import "C"

var _ C.size_t = C.expr_size_t(0)
var _ C.ptrdiff_t = C.expr_ptrdiff_t(0)
var _ C.size_t = C.byte_count(C.count_t(0))
var _ C.size_t = C.strlen(nil)
`
	for _, tc := range []struct {
		target   string
		arch     string
		sizeType string
		diffType string
	}{
		{"armv6m-unknown-unknown-eabi", "arm", "_Cgo_uint", "_Cgo_int"},
		{"aarch64-unknown-linux-gnu", "arm64", "_Cgo_ulong", "_Cgo_long"},
		{"wasm32-unknown-unknown", "wasm", "_Cgo_ulong", "_Cgo_long"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "types.go", source, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			cflags := []string{"--target=" + tc.target}
			if resourceDir := goenv.ClangResourceDir(true); resourceDir != "" {
				cflags = append(cflags, "-resource-dir="+resourceDir)
			}
			cgoFiles, _, _, _, _, _, cgoErrors := Process([]*ast.File{f}, ".", "main", fset, cflags, Flags{}, "linux", tc.arch, nil)
			if len(cgoErrors) != 0 {
				t.Fatalf("cgo errors: %v", cgoErrors)
			}
			config := types.Config{
				Importer: newSimpleImporter(),
				Sizes:    types.SizesFor("gc", tc.arch),
			}
			if _, err := config.Check("", fset, append([]*ast.File{f}, cgoFiles...), nil); err != nil {
				t.Fatal(err)
			}
			wantTypes := map[string]string{
				"_Cgo_size_t":         tc.sizeType,
				"_Cgo_ptrdiff_t":      tc.diffType,
				"_Cgo_count_t":        "_Cgo_size_t",
				"_Cgo_expr_size_t":    tc.sizeType,
				"_Cgo_expr_ptrdiff_t": tc.diffType,
			}
			ast.Inspect(cgoFiles[0], func(node ast.Node) bool {
				spec, ok := node.(*ast.TypeSpec)
				if !ok {
					return true
				}
				want, ok := wantTypes[spec.Name.Name]
				if !ok {
					return true
				}
				got, ok := spec.Type.(*ast.Ident)
				if !ok || got.Name != want {
					t.Errorf("%s: got %v, want %s", spec.Name.Name, spec.Type, want)
				}
				delete(wantTypes, spec.Name.Name)
				return true
			})
			for name := range wantTypes {
				t.Errorf("missing type %s", name)
			}
		})
	}
}

func TestStdintTypesAreTheCType(t *testing.T) {
	check := func(t *testing.T, target, arch, source string) error {
		t.Helper()
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "types.go", source, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		// Freestanding: clang's own stdint.h, not the host libc's, which a
		// cross target cannot find.
		cflags := []string{"--target=" + target, "-ffreestanding"}
		if resourceDir := goenv.ClangResourceDir(true); resourceDir != "" {
			cflags = append(cflags, "-resource-dir="+resourceDir)
		}
		cgoFiles, _, _, _, _, _, cgoErrors := Process([]*ast.File{f}, ".", "main", fset, cflags, Flags{}, "linux", arch, nil)
		if len(cgoErrors) != 0 {
			t.Fatalf("cgo errors: %v", cgoErrors)
		}
		config := types.Config{Importer: newSimpleImporter(), Sizes: types.SizesFor("gc", arch)}
		_, err = config.Check("", fset, append([]*ast.File{f}, cgoFiles...), nil)
		return err
	}
	for _, tc := range []struct {
		target  string
		arch    string
		int64   string // the C type int64_t typedefs on this target
		uintptr string // the C type uintptr_t typedefs on this target
	}{
		{"armv6m-unknown-unknown-eabi", "arm", "longlong", "uint"},
		{"aarch64-unknown-linux-gnu", "arm64", "long", "ulong"},
		{"wasm32-unknown-unknown", "wasm", "longlong", "ulong"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			sameType := `package main

/*
#include <stdint.h>
int8_t id(int8_t x);
*/
import "C"

var s C.schar
var _ C.int8_t = s
var u C.uchar
var _ C.uint8_t = u
var _ C.` + tc.int64 + ` = C.int64_t(0)
var _ C.` + tc.uintptr + ` = C.uintptr_t(0)
var _ C.int8_t = C.id(0)
`
			if err := check(t, tc.target, tc.arch, sameType); err != nil {
				t.Errorf("a stdint.h type should be the C type it typedefs: %v", err)
			}
			notGoInt8 := `package main

/*
#include <stdint.h>
*/
import "C"

var _ int8 = C.int8_t(5)
`
			if err := check(t, tc.target, tc.arch, notGoInt8); err == nil {
				t.Error("C.int8_t should not be assignable to int8 without a conversion")
			}
		})
	}
}

func TestCGoBuildConstraints(t *testing.T) {
	p := &cgoPackage{
		goos:       "darwin",
		goarch:     "arm64",
		buildTags:  []string{"llvm22"},
		packageDir: "testdata",
		fset:       token.NewFileSet(),
	}
	text := `#cgo CFLAGS: -DUNCONDITIONAL
#cgo darwin,arm64 CFLAGS: -DTARGET
#cgo darwin,!amd64 CFLAGS: -DNEGATED
#cgo unix CFLAGS: -DUNIX
#cgo cgo CFLAGS: -DCGO
#cgo gc CFLAGS: -DGC
#cgo linux,amd64 darwin,arm64 LDFLAGS: -lconditional
#cgo llvm22 CFLAGS: -DLLVM22
#cgo !llvm23 CFLAGS: -DNOTLLVM23
#cgo llvm23 CFLAGS: -DWRONGTAG
#cgo (darwin&&arm64)&&llvm22 CFLAGS: -DMODERN
#cgo darwin,amd64 CFLAGS: -DWRONGARCH
#cgo linux CFLAGS: -DWRONGOS`

	p.parseCGoPreprocessorLines(text, token.NoPos)
	if len(p.errors) != 0 {
		t.Fatalf("unexpected #cgo errors: %v", p.errors)
	}

	wantCFlags := []string{"-DUNCONDITIONAL", "-DTARGET", "-DNEGATED", "-DUNIX", "-DCGO", "-DGC", "-DLLVM22", "-DNOTLLVM23", "-DMODERN"}
	if !reflect.DeepEqual(p.cflags, wantCFlags) {
		t.Errorf("CFLAGS = %v, want %v", p.cflags, wantCFlags)
	}
	wantLDFlags := []string{"-lconditional"}
	if !reflect.DeepEqual(p.ldflags, wantLDFlags) {
		t.Errorf("LDFLAGS = %v, want %v", p.ldflags, wantLDFlags)
	}
}

func TestCGoFlagsSingleQuotedBackslashes(t *testing.T) {
	p := &cgoPackage{fset: token.NewFileSet()}
	p.parseCGoPreprocessorLines(`#cgo CFLAGS: -DVALUE='C:\tools\flash'`, token.NoPos)
	if len(p.errors) != 0 {
		t.Fatal(p.errors)
	}
	if want := []string{`-DVALUE=C:\tools\flash`}; !reflect.DeepEqual(p.cflags, want) {
		t.Errorf("CFLAGS = %q, want %q", p.cflags, want)
	}
}

func TestCGoFlagsQuoting(t *testing.T) {
	dir := t.TempDir()
	p := &cgoPackage{fset: token.NewFileSet(), packageDir: dir}
	text := `#cgo CPPFLAGS: -DCPP='two\ words'
#cgo CFLAGS: -DC='two\ words'
#cgo CXXFLAGS: -DCXX="two\ words"
#cgo LDFLAGS: -L"lib\ dir"`
	p.parseCGoPreprocessorLines(text, token.NoPos)
	if len(p.errors) != 0 {
		t.Fatal(p.errors)
	}
	for _, tc := range []struct {
		name string
		got  []string
		want []string
	}{
		{"CPPFLAGS", p.cppflags, []string{`-DCPP=two\ words`}},
		{"CFLAGS", p.cflags, []string{`-DC=two\ words`}},
		{"CXXFLAGS", p.cxxflags, []string{"-DCXX=two words"}},
		{"LDFLAGS", p.ldflags, []string{"-L" + filepath.Join(dir, "lib dir")}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestCGoFlagsTrailingComment(t *testing.T) {
	p := &cgoPackage{fset: token.NewFileSet()}
	p.parseCGoPreprocessorLines(`#cgo CFLAGS: -DVALUE=1 #comment`, token.NoPos)
	if len(p.errors) != 0 {
		t.Fatal(p.errors)
	}
	if want := []string{"-DVALUE=1"}; !reflect.DeepEqual(p.cflags, want) {
		t.Errorf("CFLAGS = %q, want %q", p.cflags, want)
	}
}

func TestCGoFlagsInvalidQuoting(t *testing.T) {
	for _, directive := range []string{"CFLAGS", "CPPFLAGS", "CXXFLAGS", "LDFLAGS"} {
		for _, tc := range []struct {
			name  string
			value string
			err   string
		}{
			{"unclosed quote", `-DVALUE='unfinished`, "EOF found when expecting closing quote"},
			{"unfinished escape", `-DVALUE=unfinished\`, "EOF found after escape character"},
		} {
			t.Run(directive+"/"+tc.name, func(t *testing.T) {
				p := &cgoPackage{fset: token.NewFileSet()}
				p.parseCGoPreprocessorLines("#cgo "+directive+": "+tc.value, token.NoPos)
				if len(p.errors) != 1 || !strings.Contains(p.errors[0].Error(), "failed to parse flags in #cgo line: "+tc.err) {
					t.Fatalf("errors = %v, want %q", p.errors, tc.err)
				}
				if len(p.cflags)+len(p.cppflags)+len(p.cxxflags)+len(p.ldflags) != 0 {
					t.Fatal("invalid flags were retained")
				}
			})
		}
	}
}

func TestCGoBuildConstraintTargets(t *testing.T) {
	for _, test := range []struct {
		goos      string
		goarch    string
		buildTags []string
		condition string
		want      bool
	}{
		{"android", "arm64", nil, "linux,unix", true},
		{"illumos", "amd64", nil, "solaris,unix", true},
		{"ios", "arm64", nil, "darwin,unix", true},
		{"windows", "amd64", nil, "unix", false},
		{"linux", "arm", nil, "arm64", false},
		{"linux", "arm", nil, "arm64.v8.0", false},
		{"linux", "arm", nil, "go1.99", false},
		{"linux", "arm", []string{"go1.25", "tinygo", "board"}, "tinygo,board,go1.25", true},
		{"linux", "arm", []string{"goexperiment.boringcrypto"}, "boringcrypto", true},
		{"linux", "arm", nil, "linux&&arm", true},
		{"linux", "arm", nil, "windows||arm", true},
		{"linux", "arm", nil, "linux&&", false},
		{"linux", "arm", nil, "!!linux", false},
	} {
		t.Run(test.goos+"/"+test.goarch+"/"+test.condition, func(t *testing.T) {
			p := &cgoPackage{
				goos:      test.goos,
				goarch:    test.goarch,
				buildTags: test.buildTags,
			}
			if got := p.matchCGoBuildConstraints([]string{test.condition}); got != test.want {
				t.Errorf("condition %q = %v, want %v", test.condition, got, test.want)
			}
		})
	}
}

func TestUnexposedCanonicalType(t *testing.T) {
	const source = `package main
// typedef _BitInt(17) unsupported_t;
import "C"
var _ C.unsupported_t
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "types.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, _, _, cgoErrors := Process([]*ast.File{f}, ".", "main", fset, []string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil)
	if len(cgoErrors) != 1 || !strings.Contains(cgoErrors[0].Error(), "unknown C type: _BitInt(17) (libclang type kind Unexposed)") {
		t.Fatalf("unexpected cgo errors: %v", cgoErrors)
	}
}

func TestCGoCompilerFlags(t *testing.T) {
	source := `package main
/*
#cgo darwin,arm64 CPPFLAGS: -Iinclude -DSHARED=7
#cgo darwin,amd64 CPPFLAGS: -DMISMATCHED
#cgo CFLAGS: -DC_ONLY=3
#cgo darwin,arm64 CXXFLAGS: -std=c++17 -DCXX_ONLY=5
#cgo darwin,amd64 CXXFLAGS: -fdoes-not-exist
#include "foo.h"
#if defined(CXX_ONLY) || defined(CXX_ENV) || defined(MISMATCHED)
#error incorrect flags used for C parsing
#endif
*/
import "C"
const Result = C.SHARED + C.C_ONLY + C.FOO_H
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "testdata/compiler-flags.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	generated, _, cflags, cxxflags, _, _, errs := Process(
		[]*ast.File{f}, "testdata", "main", fset,
		[]string{"--target=armv6m-unknown-unknown-eabi"},
		Flags{CPPFlags: []string{"-DCPP_ENV"}, CFlags: []string{"-DC_ENV"}, CXXFlags: []string{"-DCXX_ENV"}},
		"darwin", "arm64", nil,
	)
	if len(errs) != 0 {
		t.Fatalf("CGo errors: %v", errs)
	}
	includeDir, err := filepath.Abs("testdata/include")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"-DCPP_ENV", "-I" + includeDir, "-DSHARED=7", "-DC_ENV", "-DC_ONLY=3"}; !reflect.DeepEqual(cflags, want) {
		t.Errorf("C flags = %v, want %v", cflags, want)
	}
	if want := []string{"-DCPP_ENV", "-I" + includeDir, "-DSHARED=7", "-DCXX_ENV", "-std=c++17", "-DCXX_ONLY=5"}; !reflect.DeepEqual(cxxflags, want) {
		t.Errorf("C++ flags = %v, want %v", cxxflags, want)
	}
	config := types.Config{Importer: newSimpleImporter(), Sizes: types.SizesFor("gccgo", "arm")}
	pkg, err := config.Check("main", fset, append([]*ast.File{f}, generated...), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pkg.Scope().Lookup("Result").(*types.Const).Val().ExactString(); got != "11" {
		t.Errorf("Result = %s, want 11", got)
	}
}

func TestCGoCompilerFlagValidation(t *testing.T) {
	for _, directive := range []string{"CPPFLAGS", "CXXFLAGS"} {
		t.Run(directive, func(t *testing.T) {
			p := &cgoPackage{fset: token.NewFileSet()}
			p.parseCGoPreprocessorLines("#cgo "+directive+": -fdoes-not-exist", token.NoPos)
			if len(p.errors) != 1 || !strings.Contains(p.errors[0].Error(), "invalid flag: -fdoes-not-exist") {
				t.Fatalf("errors = %v, want invalid flag error", p.errors)
			}
		})
	}
}

func TestCGoUnsigned(t *testing.T) {
	source := `package main
// unsigned int identity(unsigned int value);
import "C"
var value C.unsigned
var _ C.uint = value
var _ C.unsigned = C.uint(1)
var _ = C.identity(C.unsigned(2))
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "unsigned.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	generated, _, _, _, _, _, errs := Process(
		[]*ast.File{f}, ".", "main", fset,
		[]string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil,
	)
	if len(errs) != 0 {
		t.Fatalf("CGo errors: %v", errs)
	}
	config := types.Config{Importer: newSimpleImporter(), Sizes: types.SizesFor("gccgo", "arm")}
	if _, err := config.Check("main", fset, append([]*ast.File{f}, generated...), nil); err != nil {
		t.Fatal(err)
	}
}

// TestCGoSharedMacros checks that two files may define the same macro, as two
// files that include the same header do, and that different values still fail.
func TestCGoSharedMacros(t *testing.T) {
	process := func(macroA, macroB string) []error {
		fset := token.NewFileSet()
		var files []*ast.File
		for i, macro := range []string{macroA, macroB} {
			src := "package main\n\n/*\n#define VALUE " + macro + "\n*/\nimport \"C\"\n\nconst c" + strconv.Itoa(i) + " = C.VALUE\n"
			f, err := parser.ParseFile(fset, "file"+strconv.Itoa(i)+".go", src, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		_, _, _, _, _, _, errs := Process(files, "testdata", "main", fset, []string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil)
		return errs
	}

	for _, macro := range []string{"(1)", "1 + 2", "(-1)", "((1 << 2) | 3)"} {
		if errs := process(macro, macro); len(errs) != 0 {
			t.Errorf("same macro %q in two files: unexpected errors %v", macro, errs)
		}
	}
	for _, pair := range [][2]string{{"(1)", "(2)"}, {"1 + 2", "1 - 2"}, {"(-1)", "(-2)"}} {
		errs := process(pair[0], pair[1])
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "with a different type") {
			t.Errorf("macros %q and %q: expected a conflict error, got %v", pair[0], pair[1], errs)
		}
	}
}

func TestCGoMacroParameterShadowsType(t *testing.T) {
	source := `package main
/*
typedef int flag_t;
#define F(flag_t) ((flag_t) - 1)
#define TYPEDEF_RESULT F(5)
#define G(int) ((int) * 2)
#define BUILTIN_RESULT G(5)
#define H(flag_t) (flag_t)
#define PAREN_RESULT H(5)
*/
import "C"
const (
	gotTypedef = C.TYPEDEF_RESULT
	gotBuiltin = C.BUILTIN_RESULT
	gotParen = C.PAREN_RESULT
)
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "macro.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	generated, _, _, _, _, _, errs := Process(
		[]*ast.File{f}, ".", "main", fset,
		[]string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil,
	)
	if len(errs) != 0 {
		t.Fatalf("CGo errors: %v", errs)
	}
	config := types.Config{Importer: newSimpleImporter(), Sizes: types.SizesFor("gccgo", "arm")}
	pkg, err := config.Check("main", fset, append([]*ast.File{f}, generated...), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want string
	}{
		{"gotTypedef", "4"},
		{"gotBuiltin", "10"},
		{"gotParen", "5"},
	} {
		if got := pkg.Scope().Lookup(tc.name).(*types.Const).Val().ExactString(); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestCGoMacroCastMultipleFiles(t *testing.T) {
	for _, tc := range []struct {
		name         string
		first        string
		second       string
		want         string
		inconsistent bool
	}{
		{"direct cast", "(flag_t)1", "(flag_t)1", "1", false},
		{"binary expression", "((flag_t)(1 << 0))", "((flag_t)(1 << 0))", "1", false},
		{"unary expression", "((int)-1)", "((int)-1)", "-1", false},
		{"nested casts", "((flag_t)((int)1))", "((flag_t)((int)1))", "1", false},
		{"different cast types", "(flag_t)1", "(int)1", "", true},
		{"different cast arguments", "(flag_t)1", "(flag_t)2", "", true},
		{"different binary operators", "((flag_t)(1 + 2))", "((flag_t)(1 - 2))", "", true},
		{"different unary operands", "((int)-1)", "((int)-2)", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			var files []*ast.File
			for i, expr := range []string{tc.first, tc.second} {
				source := fmt.Sprintf(`package main
/*
typedef int flag_t;
#define RESULT %s
*/
import "C"
const value%d = C.RESULT
`, expr, i)
				f, err := parser.ParseFile(fset, fmt.Sprintf("macro%d.go", i), source, parser.ParseComments)
				if err != nil {
					t.Fatal(err)
				}
				files = append(files, f)
			}
			generated, _, _, _, _, _, errs := Process(
				files, ".", "main", fset,
				[]string{"--target=armv6m-unknown-unknown-eabi"}, Flags{}, "linux", "arm", nil,
			)
			if tc.inconsistent {
				if len(errs) != 1 || !strings.Contains(errs[0].Error(), "RESULT defined previously") {
					t.Fatalf("CGo errors: %v, want inconsistent definition", errs)
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("CGo errors: %v", errs)
			}
			config := types.Config{Importer: newSimpleImporter(), Sizes: types.SizesFor("gccgo", "arm")}
			pkg, err := config.Check("main", fset, append(files, generated...), nil)
			if err != nil {
				t.Fatal(err)
			}
			for i := range files {
				name := fmt.Sprintf("value%d", i)
				if got := pkg.Scope().Lookup(name).(*types.Const).Val().ExactString(); got != tc.want {
					t.Errorf("%s = %s, want %s", name, got, tc.want)
				}
			}
		})
	}
}

func Test_cgoPackage_isEquivalentAST(t *testing.T) {
	fieldA := &ast.Field{Type: &ast.BasicLit{Kind: token.STRING, Value: "a"}}
	fieldB := &ast.Field{Type: &ast.BasicLit{Kind: token.STRING, Value: "b"}}
	listOfFieldA := &ast.FieldList{List: []*ast.Field{fieldA}}
	listOfFieldB := &ast.FieldList{List: []*ast.Field{fieldB}}
	funcDeclA := &ast.FuncDecl{Name: &ast.Ident{Name: "a"}, Type: &ast.FuncType{Params: &ast.FieldList{}, Results: listOfFieldA}}
	funcDeclB := &ast.FuncDecl{Name: &ast.Ident{Name: "b"}, Type: &ast.FuncType{Params: &ast.FieldList{}, Results: listOfFieldB}}
	funcDeclNoResults := &ast.FuncDecl{Name: &ast.Ident{Name: "C"}, Type: &ast.FuncType{Params: &ast.FieldList{}}}
	one := &ast.BasicLit{Kind: token.INT, Value: "1"}
	two := &ast.BasicLit{Kind: token.INT, Value: "2"}

	testCases := []struct {
		name     string
		a, b     ast.Node
		expected bool
	}{
		{
			name:     "both nil",
			expected: true,
		},
		{
			name:     "not same type",
			a:        fieldA,
			b:        &ast.FuncDecl{},
			expected: false,
		},
		{
			name:     "Field same",
			a:        fieldA,
			b:        fieldA,
			expected: true,
		},
		{
			name:     "Field different",
			a:        fieldA,
			b:        fieldB,
			expected: false,
		},
		{
			name:     "FuncDecl Type Results nil",
			a:        funcDeclNoResults,
			b:        funcDeclNoResults,
			expected: true,
		},
		{
			name:     "FuncDecl Type Results same",
			a:        funcDeclA,
			b:        funcDeclA,
			expected: true,
		},
		{
			name:     "FuncDecl Type Results different",
			a:        funcDeclA,
			b:        funcDeclB,
			expected: false,
		},
		{
			name:     "FuncDecl Type Results a nil",
			a:        funcDeclNoResults,
			b:        funcDeclB,
			expected: false,
		},
		{
			name:     "FuncDecl Type Results b nil",
			a:        funcDeclA,
			b:        funcDeclNoResults,
			expected: false,
		},
		{
			name:     "ParenExpr same",
			a:        &ast.ParenExpr{X: one},
			b:        &ast.ParenExpr{X: one},
			expected: true,
		},
		{
			name:     "ParenExpr different",
			a:        &ast.ParenExpr{X: one},
			b:        &ast.ParenExpr{X: two},
			expected: false,
		},
		{
			name:     "BinaryExpr same",
			a:        &ast.BinaryExpr{X: one, Op: token.ADD, Y: two},
			b:        &ast.BinaryExpr{X: one, Op: token.ADD, Y: two},
			expected: true,
		},
		{
			name:     "BinaryExpr different operator",
			a:        &ast.BinaryExpr{X: one, Op: token.ADD, Y: two},
			b:        &ast.BinaryExpr{X: one, Op: token.SUB, Y: two},
			expected: false,
		},
		{
			name:     "BinaryExpr different operand",
			a:        &ast.BinaryExpr{X: one, Op: token.ADD, Y: two},
			b:        &ast.BinaryExpr{X: one, Op: token.ADD, Y: one},
			expected: false,
		},
		{
			name:     "UnaryExpr same",
			a:        &ast.UnaryExpr{Op: token.SUB, X: one},
			b:        &ast.UnaryExpr{Op: token.SUB, X: one},
			expected: true,
		},
		{
			name:     "UnaryExpr different",
			a:        &ast.UnaryExpr{Op: token.SUB, X: one},
			b:        &ast.UnaryExpr{Op: token.XOR, X: one},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			p := &cgoPackage{}
			if got := p.isEquivalentAST(tc.a, tc.b); tc.expected != got {
				t.Errorf("expected %v, got %v", tc.expected, got)
			}
		})
	}
}

// simpleImporter implements the types.Importer interface, but only allows
// importing the syscall and unsafe packages.
type simpleImporter struct {
	syscallPkg *types.Package
}

func newSimpleImporter() *simpleImporter {
	i := &simpleImporter{}

	// Implement a dummy syscall package with the Errno type.
	i.syscallPkg = types.NewPackage("syscall", "syscall")
	obj := types.NewTypeName(token.NoPos, i.syscallPkg, "Errno", nil)
	named := types.NewNamed(obj, nil, nil)
	i.syscallPkg.Scope().Insert(obj)
	named.SetUnderlying(types.Typ[types.Uintptr])
	sig := types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(types.NewParam(token.NoPos, i.syscallPkg, "", types.Typ[types.String])), false)
	named.AddMethod(types.NewFunc(token.NoPos, i.syscallPkg, "Error", sig))
	i.syscallPkg.MarkComplete()

	return i
}

// Import implements the Importer interface. For testing usage only: it only
// supports importing the unsafe package.
func (i *simpleImporter) Import(path string) (*types.Package, error) {
	switch path {
	case "syscall":
		return i.syscallPkg, nil
	case "unsafe":
		return types.Unsafe, nil
	default:
		return nil, fmt.Errorf("importer not implemented for package %s", path)
	}
}

// formatDiagnostic formats the error message to be an indented comment. It
// also fixes Windows path name issues (backward slashes).
func formatDiagnostic(err error) string {
	var msg string
	switch err := err.(type) {
	case scanner.Error:
		msg = err.Pos.String() + ": " + err.Msg
	default:
		msg = err.Error()
	}
	if runtime.GOOS == "windows" {
		// Fix Windows path slashes.
		msg = strings.ReplaceAll(msg, "testdata\\", "testdata/")
	}
	return "//     " + msg + "\n"
}
