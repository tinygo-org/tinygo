package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func loadRepoTargets(t *testing.T) targetFiles {
	t.Helper()
	files, err := loadTargetFiles(filepath.Join("..", "..", "targets"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func loadRules(t *testing.T) ruleSet {
	t.Helper()
	r := ruleSet{examples: allExamples}
	rules(&r)
	if r.err != nil {
		t.Fatal(r.err)
	}
	return r
}

func TestExamplesExist(t *testing.T) {
	for _, e := range loadRules(t).examples {
		if _, err := os.Stat(filepath.Join("..", "..", "src", e.path)); err != nil {
			t.Errorf("rules.go:%d: %v", e.line, err)
		}
	}
}

// TestMachineTagsHaveExample fails when a target sets a machine.* tag that no
// example in rules.go requires.
func TestMachineTagsHaveExample(t *testing.T) {
	r := loadRules(t)
	required := map[string]bool{}
	for tag := range r.untested {
		required[tag] = true
	}
	for _, e := range r.examples {
		for _, tag := range e.tags {
			required[tag] = true
		}
	}
	set := map[string]bool{}
	for name, f := range loadRepoTargets(t) {
		for _, tag := range f.BuildTags {
			if strings.HasPrefix(tag, "machine.") {
				set[tag] = true
				if !required[tag] {
					t.Errorf("targets/%s.json sets %s, but no example in rules.go requires it", name, tag)
				}
			}
		}
	}
	for tag := range required {
		if strings.HasPrefix(tag, "machine.") && !set[tag] {
			t.Errorf("rules.go requires %s, but no target sets it", tag)
		}
	}
}

func TestParentOf(t *testing.T) {
	files := loadRepoTargets(t)
	for name, want := range map[string]string{
		"arduino-due":    "atsam3x8e",
		"esp32-psram":    "esp32",
		"stm32f4disco":   "stm32f4",
		"stm32f4disco-1": "stm32f4",
		"simavr":         "atmega1284p",
		"xiao-ble":       "nrf52840",
		"pico-plus2":     "rp2350",
		"xiao-esp32c6":   "esp32c6",
		"wasip1":         "wasip1",
		"microbit-v2":    "nrf52833",
		"nucleo-l031k6":  "stm32l0",
	} {
		if got := files.parentOf(name).name; got != want {
			t.Errorf("parentOf(%s) = %s, want %s", name, got, want)
		}
	}
}

func TestPlanOneTargetPerParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expected output paths use forward slashes")
	}
	files := targetFiles{
		"parent":  {InheritableOnly: true, BuildTags: []string{"machine.uart"}},
		"esp":     {InheritableOnly: true, BuildTags: []string{"machine.uart"}, BinaryFormat: "esp32c3"},
		"target1": {Inherits: []string{"parent"}},
		"target2": {Inherits: []string{"parent"}},
		"target3": {Inherits: []string{"esp"}},
		"host":    {},
	}
	tags := map[string][]string{
		"target1": {"machine.uart"},
		"target2": {"machine.uart"},
		"target3": {"machine.uart"},
	}
	r := ruleSet{examples: []*exampleRule{{path: "examples/echo", tags: []string{"machine.uart"}}}}
	var got []string
	for _, b := range plan(r, files, tags, "out") {
		got = append(got, strings.Join(b.args(), " "))
	}
	want := []string{
		"build -size short -o out/smoke.hex -target=target1 examples/echo",
		"build -size short -o out/smoke.bin -target=target3 examples/echo",
	}
	if !slices.Equal(got, want) {
		t.Errorf("plan:\n got %q\nwant %q", got, want)
	}
}

func TestSkipRulesMatch(t *testing.T) {
	r := loadRules(t)
	files := loadRepoTargets(t)
	if err := bindTargets(files); err != nil {
		t.Fatal(err)
	}
	parents := map[*targetFile]bool{}
	for _, name := range files.targets() {
		parents[files.parentOf(name)] = true
	}
	for _, s := range r.skips {
		if !parents[s.target.file] {
			t.Errorf("rules.go:%d: no target has parent %s", s.line, s.target.name)
		}
	}
	for _, f := range r.folds {
		for _, c := range []*targetRef{f.target, f.into} {
			if !parents[c.file] {
				t.Errorf("rules.go:%d: no target has parent %s", f.line, c.name)
			}
		}
	}
}

func TestBuildRulesBuildable(t *testing.T) {
	r := loadRules(t)
	if err := bindTargets(loadRepoTargets(t)); err != nil {
		t.Fatal(err)
	}
	for _, b := range r.builds {
		if b.target.file.InheritableOnly {
			t.Errorf("rules.go:%d: %s is inheritable-only", b.line, b.target.name)
		}
	}
}

func TestShard(t *testing.T) {
	skip := &skipRule{}
	builds := []build{{target: "a"}, {target: "b", skip: skip}, {target: "c"}, {target: "d"}, {target: "e"}}
	var got [][]string
	for index := 1; index <= 2; index++ {
		var targets []string
		for _, b := range shard(builds, index, 2) {
			targets = append(targets, b.target)
		}
		got = append(got, targets)
	}
	if !slices.Equal(got[0], []string{"a", "d"}) || !slices.Equal(got[1], []string{"c", "e"}) {
		t.Errorf("shards = %q", got)
	}
}
