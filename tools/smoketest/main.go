// Smoketest builds each example in rules.go on one target per parent target
// that provides the build tags of the example.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type exampleRule struct {
	path string
	tags []string
	line int
}

type skipRule struct {
	example *exampleRule
	target  *targetRef
	reason  string
	line    int
}

// A targetRef names a file in targets that rules.go uses. bindTargets sets file.
type targetRef struct {
	name string
	line int
	file *targetFile
}

// allTargets holds the targets that rules.go declares.
var allTargets []*targetRef

func target(name string) *targetRef {
	_, _, line, _ := runtime.Caller(1)
	c := &targetRef{name: name, line: line}
	allTargets = append(allTargets, c)
	return c
}

// bindTargets sets the file of each target that rules.go declares.
func bindTargets(files targetFiles) error {
	for _, c := range allTargets {
		c.file = files[c.name]
		if c.file == nil {
			return fmt.Errorf("rules.go:%d: targets/%s.json does not exist", c.line, c.name)
		}
	}
	return nil
}

// buildRule builds example on target whatever the tags of the target.
type buildRule struct {
	example *exampleRule
	target  *targetRef
	line    int
}

type ruleSet struct {
	examples []*exampleRule
	untested map[string]string // tag to reason
	skips    []skipRule
	builds   []buildRule
	folds    []foldRule
	err      error
}

// A foldRule skips the examples on parent target that the plan also builds on
// parent into.
type foldRule struct {
	target *targetRef
	into   *targetRef
	reason string
	line   int
}

func (r *ruleSet) fold(target, into *targetRef, reason string) {
	_, _, line, _ := runtime.Caller(1)
	if r.err == nil && reason == "" {
		r.err = fmt.Errorf("rules.go:%d: fold of %s needs a reason", line, target.name)
	}
	r.folds = append(r.folds, foldRule{target, into, reason, line})
}

// build adds explicit builds of example, for examples that no tag selects on
// these targets.
func (r *ruleSet) build(example *exampleRule, targets ...*targetRef) {
	_, _, line, _ := runtime.Caller(1)
	for _, t := range targets {
		r.builds = append(r.builds, buildRule{example, t, line})
	}
}

// skip excludes example on the parent target that -plan prints.
func (r *ruleSet) skip(example *exampleRule, target *targetRef, reason string) {
	_, _, line, _ := runtime.Caller(1)
	if r.err == nil && reason == "" {
		r.err = fmt.Errorf("rules.go:%d: skip of %s on %s needs a reason", line, example.path, target.name)
	}
	r.skips = append(r.skips, skipRule{example, target, reason, line})
}

func (r *ruleSet) skipFor(example *exampleRule, parent *targetFile) *skipRule {
	for i, s := range r.skips {
		if s.example == example && s.target.file == parent {
			return &r.skips[i]
		}
	}
	return nil
}

func (r *ruleSet) noExample(tag, reason string) {
	_, _, line, _ := runtime.Caller(1)
	if r.err == nil && reason == "" {
		r.err = fmt.Errorf("rules.go:%d: %s needs a reason", line, tag)
	}
	if r.untested == nil {
		r.untested = map[string]string{}
	}
	r.untested[tag] = reason
}

// allExamples holds the examples that rules.go declares, in order.
var allExamples []*exampleRule

func example(path string, tags ...string) *exampleRule {
	_, _, line, _ := runtime.Caller(1)
	if slices.ContainsFunc(allExamples, func(e *exampleRule) bool { return e.path == path }) {
		panic(fmt.Sprintf("rules.go:%d: %s is listed twice", line, path))
	}
	e := &exampleRule{path, tags, line}
	allExamples = append(allExamples, e)
	return e
}

// targetFile holds the fields of a targets/*.json file that the tool reads
// before inheritance.
type targetFile struct {
	name            string
	Inherits        []string `json:"inherits"`
	InheritableOnly bool     `json:"inheritable-only"`
	BuildTags       []string `json:"build-tags"`
	BinaryFormat    string   `json:"binary-format"`
}

type targetFiles map[string]*targetFile

func loadTargetFiles(dir string) (targetFiles, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	files := targetFiles{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		f := new(targetFile)
		if err := json.Unmarshal(data, f); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		f.name = strings.TrimSuffix(filepath.Base(path), ".json")
		files[f.name] = f
	}
	return files, nil
}

// targets returns the targets that are not inheritable-only, in sorted order.
func (files targetFiles) targets() []string {
	var names []string
	for name, f := range files {
		if !f.InheritableOnly {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// setsMachineTag ignores machine.gpio, because CPU target files such as
// cortex-m4 set it.
func setsMachineTag(f *targetFile) bool {
	return slices.ContainsFunc(f.BuildTags, func(tag string) bool {
		return strings.HasPrefix(tag, "machine.") && tag != "machine.gpio"
	})
}

// parentOf returns the nearest inheritable-only parent of target name that
// sets a machine.* tag. If there is none, it returns the nearest such parent
// of any kind, and then the target itself.
func (files targetFiles) parentOf(name string) *targetFile {
	for _, inheritableOnly := range []bool{true, false} {
		queue := slices.Clone(files[name].Inherits)
		for len(queue) > 0 {
			f := files[queue[0]]
			queue = queue[1:]
			if f == nil {
				continue
			}
			if setsMachineTag(f) && (f.InheritableOnly || !inheritableOnly) {
				return f
			}
			queue = append(queue, f.Inherits...)
		}
	}
	return files[name]
}

// binaryFormat resolves binary-format in the same order as
// compileopts.TargetSpec.resolveInherits.
func (files targetFiles) binaryFormat(name string) string {
	f := files[name]
	if f == nil {
		return ""
	}
	format := ""
	for _, parent := range f.Inherits {
		if parentFormat := files.binaryFormat(parent); parentFormat != "" {
			format = parentFormat
		}
	}
	if f.BinaryFormat != "" {
		format = f.BinaryFormat
	}
	return format
}

type build struct {
	example *exampleRule
	target  string
	parent  *targetFile
	output  string
	skip    *skipRule
	line    int // rules.go line that selects the build
}

func (b build) args() []string {
	return []string{"build", "-size", "short", "-o", b.output, "-target=" + b.target, b.example.path}
}

func buildTags(tinygo, name string) ([]string, error) {
	out, err := exec.Command(tinygo, "info", "-json", "-target="+name).Output()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("tinygo info -target=%s: %s", name, bytes.TrimSpace(exitErr.Stderr))
	}
	if err != nil {
		return nil, fmt.Errorf("tinygo info -target=%s: %w", name, err)
	}
	var info struct {
		BuildTags []string `json:"build_tags"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("tinygo info -target=%s: %w", name, err)
	}
	return info.BuildTags, nil
}

// plan returns one build per example and parent target. Of the targets of a
// parent that provide all tags of an example, it uses the first in sorted
// order.
func plan(rules ruleSet, files targetFiles, tags map[string][]string, outDir string) []build {
	var builds []build
	for _, example := range rules.examples {
		if len(example.tags) == 0 {
			continue
		}
		seen := map[*targetFile]bool{}
		for _, name := range files.targets() {
			if !containsAll(tags[name], example.tags) {
				continue
			}
			parent := files.parentOf(name)
			if seen[parent] {
				continue
			}
			seen[parent] = true
			output := filepath.Join(outDir, "smoke"+outputExt(files, tags, name))
			builds = append(builds, build{example, name, parent, output, rules.skipFor(example, parent), example.line})
		}
	}
	for _, f := range rules.folds {
		for i, b := range builds {
			if b.skip != nil || b.parent != f.target.file {
				continue
			}
			if slices.ContainsFunc(builds, func(other build) bool {
				return other.example == b.example && other.parent == f.into.file && other.skip == nil
			}) {
				builds[i].skip = &skipRule{b.example, f.target, f.reason, f.line}
			}
		}
	}
	for _, b := range rules.builds {
		name := b.target.name
		if slices.ContainsFunc(builds, func(other build) bool {
			return other.example == b.example && other.target == name && other.skip == nil
		}) {
			continue
		}
		output := filepath.Join(outDir, "smoke"+outputExt(files, tags, name))
		builds = append(builds, build{b.example, name, files.parentOf(name), output, nil, b.line})
	}
	return builds
}

// outputExt returns .wasm for WebAssembly targets. An ESP .bin output also
// builds the ESP image, as in smoketest.mk.
func outputExt(files targetFiles, tags map[string][]string, name string) string {
	switch {
	case slices.Contains(tags[name], "tinygo.wasm"):
		return ".wasm"
	case strings.HasPrefix(files.binaryFormat(name), "esp"):
		return ".bin"
	default:
		return ".hex"
	}
}

// shard returns the builds of shard index of count. It deals the builds that
// rules.go does not skip to the shards in turn.
func shard(builds []build, index, count int) []build {
	var out []build
	runnable := 0
	for _, b := range builds {
		if b.skip != nil {
			continue
		}
		if runnable%count+1 == index {
			out = append(out, b)
		}
		runnable++
	}
	return out
}

func parseShard(s string) (index, count int, err error) {
	i, c, ok := strings.Cut(s, "/")
	index, indexErr := strconv.Atoi(i)
	count, countErr := strconv.Atoi(c)
	if !ok || indexErr != nil || countErr != nil || index < 1 || index > count {
		return 0, 0, fmt.Errorf("invalid shard %q (expected index/count, 1 <= index <= count)", s)
	}
	return index, count, nil
}

func containsAll(have, want []string) bool {
	for _, tag := range want {
		if !slices.Contains(have, tag) {
			return false
		}
	}
	return true
}

func main() {
	printPlan := flag.Bool("plan", false, "print the build commands and do not run them")
	outDir := flag.String("o", "build/smoke/target", "output directory")
	shardFlag := flag.String("shard", "1/1", "run one shard of the builds (index/count, starting at 1)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: smoketest [-plan] [-o DIR] [-shard=i/n] TINYGO")
		os.Exit(2)
	}
	index, count, err := parseShard(*shardFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *outDir, *printPlan, index, count); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(tinygo, outDir string, printPlan bool, index, count int) error {
	r := ruleSet{examples: allExamples}
	rules(&r)
	if r.err != nil {
		return r.err
	}
	root, err := exec.Command(tinygo, "env", "TINYGOROOT").Output()
	if err != nil {
		return fmt.Errorf("tinygo env TINYGOROOT: %w", err)
	}
	files, err := loadTargetFiles(filepath.Join(string(bytes.TrimSpace(root)), "targets"))
	if err != nil {
		return err
	}
	if err := bindTargets(files); err != nil {
		return err
	}
	tags := map[string][]string{}
	for _, name := range files.targets() {
		if tags[name], err = buildTags(tinygo, name); err != nil {
			return err
		}
	}
	builds := plan(r, files, tags, outDir)
	if count > 1 {
		builds = shard(builds, index, count)
	}
	if printPlan {
		for _, b := range builds {
			if b.skip != nil {
				fmt.Printf("# rules.go:%d %s skipped: %s\n", b.skip.line, b.parent.name, b.skip.reason)
				continue
			}
			fmt.Printf("# rules.go:%d %s\n", b.line, b.parent.name)
			fmt.Println(tinygo, strings.Join(b.args(), " "))
		}
		return nil
	}
	if err := os.MkdirAll(outDir, 0o777); err != nil {
		return err
	}
	var failed []string
	ran := 0
	for _, b := range builds {
		if b.skip != nil {
			continue
		}
		ran++
		fmt.Println(tinygo, strings.Join(b.args(), " "))
		cmd := exec.Command(tinygo, b.args()...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			failed = append(failed, fmt.Sprintf("-target=%s %s", b.target, b.example.path))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d builds failed:\n\t%s", len(failed), ran, strings.Join(failed, "\n\t"))
	}
	return nil
}
