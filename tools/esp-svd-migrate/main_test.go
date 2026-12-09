package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRegisterMethodRewrite(t *testing.T) {
	const input = `package probe

import "device/esp"

var read = esp.TIMG0.GetT0UPDATE
var write = esp.TIMG0.SetT0UPDATE
var value = esp.APB_CTRL.GetDATE()
`
	const want = `package probe

import "device/esp"

var read = esp.TIMG0.T[0].UPDATE.Get
var write = esp.TIMG0.T[0].UPDATE.Set
var value = esp.APB_CTRL.DATE.Get()
`
	got, problems := migrateSource(t, "esp32", input)
	if got != want || problems != 0 {
		t.Fatalf("got %d problems and:\n%s\nwant no problems and:\n%s", problems, got, want)
	}
}

func TestIndexedMethodCall(t *testing.T) {
	const input = `package probe

import "device/esp"

func probe() uint32 {
	esp.DPORT.SetAPP_BB_INT_MAP(1)
	dport := esp.DPORT
	dport.SetAPP_BB_INT_MAP(0)
	return esp.DPORT.GetAPP_BB_INT_MAP()
}
`
	const want = `package probe

import "device/esp"

func probe() uint32 {
	esp.DPORT.SetCORE_1_INTR_MAP_MAP(2, 1)
	dport := esp.DPORT
	dport.SetCORE_1_INTR_MAP_MAP(2, 0)
	return esp.DPORT.GetCORE_1_INTR_MAP_MAP(2)
}
`
	got, problems := migrateSource(t, "esp32", input)
	if got != want || problems != 0 {
		t.Fatalf("got %d problems and:\n%s\nwant no problems and:\n%s", problems, got, want)
	}

	// A method value has no call to add the index to.
	const value = `package probe

import "device/esp"

var set = esp.DPORT.SetAPP_BB_INT_MAP
`
	if got, problems := migrateSource(t, "esp32", value); got != value || problems != 1 {
		t.Fatalf("got %d problems and:\n%s\nwant 1 problem and no change", problems, got)
	}
}

func TestOtherReceiver(t *testing.T) {
	// Neither the machine package nor the local type is from device/esp.
	const input = `package probe

import (
	"device/esp"
	"machine"
)

type timer struct{ T0UPDATE uint32 }

var timg = esp.TIMG0

var pin = machine.T0UPDATE
var update = timer{}.T0UPDATE
`
	if got, problems := migrateSource(t, "esp32", input); got != input || problems != 0 {
		t.Fatalf("got %d problems and:\n%s\nwant no problems and no change", problems, got)
	}
}

// migrateSource runs the migration for chip on one file with the source
// text, and returns the result and the number of problems.
func migrateSource(t *testing.T, chip, src string) (string, int) {
	t.Helper()
	all, err := loadRules()
	if err != nil {
		t.Fatal(err)
	}
	m := &migrator{chip: chip, all: all}
	if err := m.loadStub(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "probe.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	before := *writeFlag
	*writeFlag = true
	t.Cleanup(func() { *writeFlag = before })
	if err := m.dir([]string{path}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got), m.problems
}

func TestFileChips(t *testing.T) {
	m := &migrator{
		chip:  "esp32",
		all:   map[string]ruleSet{"esp32": {}, "esp32c3": {}, "esp32c6": {}},
		chips: map[string]bool{"esp32": true, "esp32c3": true, "esp32c5": true, "esp32c6": true},
	}
	for _, tt := range []struct {
		constraint string
		want       []string
	}{
		{"(tinygo && esp32) || esp32c3", []string{"esp32", "esp32c3"}},
		{"(esp32 || esp32c3) && tinygo", []string{"esp32", "esp32c3"}},
		{"!tinygo || esp32c3", []string{"esp32", "esp32c3", "esp32c6"}},
		{strings.Join([]string{
			"esp32",
			"(tagA || tagB || tagC || tagD || tagE || tagF || tagG || tagH || tagI || tagJ || tagK || tagL || tagM || tagN || tagO || tagP)",
			"tagQ",
		}, " && ") + " || esp32c3", []string{"esp32", "esp32c3"}},
		{"(esp32 && tinygo && !tinygo) || esp32c3", []string{"esp32c3"}},
		{"esp32c3 || esp32c5", []string{"esp32c3"}},
		{"esp32c5", nil},
	} {
		t.Run(tt.constraint, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "probe.go", "//go:build "+tt.constraint+"\n\npackage probe\n", parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.fileChips(f); !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWalk(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"a.go", "_a.go", ".a.go", "a.txt",
		"sub/b.go", "sub/testdata/c.go",
		"vendor/d.go", "testdata/e.go", "_old/f.go", ".git/g.go",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package p\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		path string
		want []string
	}{
		{root + "/...", []string{"a.go", "sub/b.go"}},
		{root, []string{"a.go"}},
		{filepath.Join(root, "testdata") + "/...", []string{"testdata/e.go"}},
		{filepath.Join(root, "_a.go"), []string{"_a.go"}},
	} {
		m := &migrator{dirs: map[string][]string{}}
		if err := m.walk(tt.path); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, dir := range m.order {
			for _, p := range m.dirs[dir] {
				rel, err := filepath.Rel(root, p)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, filepath.ToSlash(rel))
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("walk(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
