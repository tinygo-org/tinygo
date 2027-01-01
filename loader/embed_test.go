package loader

import "testing"

func TestEmbedPatternHiddenFiles(t *testing.T) {
	for _, tc := range []struct {
		pattern, name string
		want          bool
	}{
		{"a", "a/b/foo.txt", true},
		{"a", "a/b/.hidden", false},
		{"a", "a/_b/foo.txt", false},
		{"a/b/.hidden", "a/b/.hidden", true},
		{"all:a", "a/b/foo.txt", true},
		{"all:a", "a/b/.hidden", true},
		{"all:a", "a/_b/foo.txt", true},
		{"all:a", "b/.hidden", false},
	} {
		pattern, err := newEmbedPattern(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := pattern.Match(tc.name); got != tc.want {
			t.Errorf("pattern %q matches %q = %v, want %v", tc.pattern, tc.name, got, tc.want)
		}
	}
}

func TestEmbedDirectivePlacement(t *testing.T) {
	const header = "package main\nimport \"embed\"\nvar _ embed.FS\n"
	for _, tc := range []struct {
		name, source string
		wantErr      string // no error if empty
	}{
		{"doc comment", header + "//go:embed a.txt\nvar x string", ""},
		{"blank line", header + "//go:embed a.txt\n\nvar x string", ""},
		{"comment", header + "//go:embed a.txt\n\n// x is a string.\nvar x string", ""},
		{"group", header + "var (\n\ty int\n\t//go:embed a.txt\n\n\tx string\n)", ""},
		{"alias", header + "type FS = embed.FS\n//go:embed a.txt\nvar x FS", ""},
		{"raw import", "package main\nimport _ `embed`\n//go:embed a.txt\nvar x string", ""},
		{"blank var", header + "//go:embed a.txt\nvar _ string\n//go:embed a.txt\nvar x string", ""},
		{"many patterns", header + "//go:embed b.txt `c.txt` \"a.txt\"\n//go:embed a.*\nvar x string", ""},
		{"no pattern", header + "//go:embed\nvar x string", "main.go:4:3: usage: //go:embed pattern..."},
		{"bad quote", header + "//go:embed a.txt \"b\nvar x string", "main.go:4:18: invalid quoted string in //go:embed"},
		{"bad pattern", header + "//go:embed  a.txt [ \nvar x string", "main.go:4:19: invalid pattern syntax"},
		{"initializer", header + "//go:embed a.txt\nvar x = 3", "main.go:5:9: //go:embed cannot apply to var with initializer"},
		{"after var", header + "var y int //go:embed a.txt\nvar x string", "main.go:4:13: misplaced //go:embed directive"},
		{"inside var", header + "var //go:embed a.txt\nx string", "main.go:4:7: misplaced //go:embed directive"},
		{"before group", header + "//go:embed a.txt\nvar (\n\tx string\n)", "main.go:4:3: misplaced //go:embed directive"},
		{"end of group", header + "var (\n\tx string\n\t//go:embed a.txt\n)\nvar y string", "main.go:6:4: misplaced //go:embed directive"},
		{"func", header + "//go:embed a.txt\nfunc f() {}\nvar x string", "main.go:4:3: misplaced //go:embed directive"},
		{"inside func", header + "func f() {\n\t//go:embed a.txt\n\tvar x string\n\t_ = x\n}", "main.go:5:4: misplaced //go:embed directive"},
		{"end of file", header + "var x string\n\n//go:embed a.txt", "main.go:6:3: misplaced //go:embed directive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := typecheckProgram(t, "package embed\ntype FS struct{}", "//line main.go:1:1\n"+tc.source)
			pkg := p.sorted[1]
			pkg.EmbedFiles = []string{"a.txt"}
			err := p.Parse()
			if tc.wantErr != "" {
				if want := "could not compile: " + tc.wantErr; err == nil || err.Error() != want {
					t.Fatalf("got error %v, want %s", err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if files := pkg.EmbedGlobals["x"]; len(pkg.EmbedGlobals) != 1 || len(files) != 1 || files[0].Name != "a.txt" {
				t.Errorf("EmbedGlobals = %v, want a.txt in x", pkg.EmbedGlobals)
			}
		})
	}
}
