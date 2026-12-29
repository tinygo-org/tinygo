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
