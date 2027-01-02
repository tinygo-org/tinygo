package fix

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestGCRoots(t *testing.T) {
	const header = "package probe\n\n"
	for _, test := range []struct {
		name, goarch, before, after string
	}{
		{
			name: "comments",
			before: `type T struct {
	a *int // first

	// count has a comment.
	count, limit uintptr

	// This text is not attached to a field.

	// b has a comment.
	b *int // second
}
`,
			after: `type T struct {
	a *int // first

	// This text is not attached to a field.

	// b has a comment.
	b *int // second

	// count has a comment.
	count, limit uintptr
}
`,
		},
		{
			name:   "one line",
			before: "type T struct{ a uintptr; b *int; c uintptr; d *int }\n",
			after:  "type T struct {\n\tb *int\n\td *int\n\ta uintptr\n\tc uintptr\n}\n",
		},
		{
			name:   "function and string",
			before: "type T struct {\n\tname string\n\tcall func()\n\tdata any\n}\n",
			after:  "type T struct {\n\tcall func()\n\tdata any\n\tname string\n}\n",
		},
		{
			name: "last word is a pointer",
			before: `type tail struct {
	n uintptr
	p *int
}
type T struct {
	t tail
	n uintptr
	p *int
}
`,
			after: `type tail struct {
	n uintptr
	p *int
}
type T struct {
	t tail
	p *int
	n uintptr
}
`,
		},
		{name: "grouped", before: "type T struct {\n\tn uintptr\n\ta, b *int\n\tm uintptr\n}\n"},
		{name: "strings", before: "type T struct {\n\ta, b string\n}\n"},
		{name: "no pointers", before: "type T struct {\n\ta uint8\n\tb uintptr\n}\n"},
		{name: "larger", goarch: "arm", before: "type T struct {\n\tn uint32\n\ta *int\n\tm uint64\n\tb *int\n\tk uint32\n}\n"},
		{name: "type parameter", before: "type T[P any] struct {\n\ta *int\n\tp P\n\tb *int\n}\n"},
		{name: "not selected", before: "type Other struct {\n\ta *int\n\tn uintptr\n\tb *int\n}\ntype T struct{}\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.goarch != "" {
				t.Setenv("GOOS", "linux")
				t.Setenv("GOARCH", test.goarch)
			}
			load, dir := fixture(t, map[string]string{"probe.go": header + test.before})
			analyzer := newGCRoots()
			if err := analyzer.Flags.Set("types", "T"); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			changed, err := Run(load, []*analysis.Analyzer{analyzer}, false, &output, &output)
			if err != nil {
				t.Fatal(err)
			}
			if changed != (test.after != "") {
				t.Fatalf("changed=%v\n%s", changed, &output)
			}
			if test.after == "" {
				return
			}
			if got := string(read(t, filepath.Join(dir, "probe.go"))); got != header+test.after {
				t.Fatalf("got:\n%s\nwant:\n%s", got, header+test.after)
			}
			changed, err = Run(load, []*analysis.Analyzer{analyzer}, false, &output, &output)
			if err != nil || changed {
				t.Fatalf("second fix: changed=%v, err=%v", changed, err)
			}
		})
	}
}

func TestGCRootsUnknownType(t *testing.T) {
	load, _ := fixture(t, map[string]string{"probe.go": "package probe\n"})
	analyzer := newGCRoots()
	if err := analyzer.Flags.Set("types", "missing"); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	_, err := Run(load, []*analysis.Analyzer{analyzer}, true, &output, &output)
	if err == nil || !strings.Contains(err.Error(), "no type missing") {
		t.Fatalf("got error %v", err)
	}
}
