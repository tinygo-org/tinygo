// gentable writes the rename table that esp-svd-migrate embeds.
//
// It runs gen-device-svd on the Espressif SVD files in lib/cmsis-svd and in
// lib/esp32-svd, and matches every identifier of each old device file to the
// new one by register address and field mask.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	root := flag.String("tinygo", "../..", "TinyGo source tree")
	out := flag.String("o", "data", "output directory")
	flag.Parse()
	if err := run(*root, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, out string) error {
	tmp, err := os.MkdirTemp("", "esp-svd-migrate")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	gen := filepath.Join(tmp, "gen-device-svd")
	build := exec.Command("go", "build", "-o", gen, "./tools/gen-device-svd")
	build.Dir = root
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build gen-device-svd: %w", err)
	}
	// gen-device-svd names the package after the output directory.
	oldDir := filepath.Join(tmp, "old", "esp")
	newDir := filepath.Join(tmp, "new", "esp")
	// gen-device-esp used Espressif-Community and then Espressif, so the
	// Espressif esp32.svd replaced the Espressif-Community one.
	steps := [][2]string{
		{"lib/cmsis-svd/data/Espressif-Community", oldDir},
		{"lib/cmsis-svd/data/Espressif", oldDir},
		{"lib/esp32-svd/svd", newDir},
	}
	for _, s := range steps {
		cmd := exec.Command(gen, "-source=x", "-interrupts=software", filepath.Join(root, s[0])+"/", s[1]+"/")
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("gen-device-svd %s: %w", s[0], err)
		}
	}

	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(oldDir, "*.go"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	var buf bytes.Buffer
	buf.WriteString("# chip\tkind\ttype\tpattern\treplacement\n")
	for _, oldFile := range files {
		chip := strings.TrimSuffix(filepath.Base(oldFile), ".go")
		newFile := filepath.Join(newDir, chip+".go")
		if _, err := os.Stat(newFile); err != nil {
			continue
		}
		od, err := readDevice(oldFile)
		if err != nil {
			return fmt.Errorf("%s: %w", oldFile, err)
		}
		nd, err := readDevice(newFile)
		if err != nil {
			return fmt.Errorf("%s: %w", newFile, err)
		}
		for _, r := range buildRules(od, nd) {
			fmt.Fprintf(&buf, "%s\t%s\t%s\t%s\t%s\n", chip, r.kind, r.typ, r.pattern, r.replacement)
		}
		stub, err := stubSource(oldFile)
		if err != nil {
			return fmt.Errorf("%s: %w", oldFile, err)
		}
		if err := writeGzip(filepath.Join(out, "stub-"+chip+".go.gz"), stub); err != nil {
			return err
		}
	}
	if err := writeGzip(filepath.Join(out, "renames.tsv.gz"), buf.Bytes()); err != nil {
		return err
	}
	newFiles, err := filepath.Glob(filepath.Join(newDir, "*.go"))
	if err != nil {
		return err
	}
	sort.Strings(newFiles)
	return writeTags(root, filepath.Join(out, "tags.tsv"), newFiles)
}

// writeTags writes the build tags that the TinyGo target of each chip sets,
// so esp-svd-migrate can tell which files build for a chip.
func writeTags(root, path string, files []string) error {
	var b bytes.Buffer
	b.WriteString("# chip\ttags\n")
	for _, f := range files {
		chip := strings.TrimSuffix(filepath.Base(f), ".go")
		tags := []string{chip}
		if t, err := targetTags(root, chip); err == nil {
			tags = t
		}
		tags = append(tags, "tinygo")
		sort.Strings(tags)
		fmt.Fprintf(&b, "%s\t%s\n", chip, strings.Join(tags, " "))
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// targetTags returns the build tags of targets/<name>.json and the targets it
// inherits from.
func targetTags(root, name string) ([]string, error) {
	src, err := os.ReadFile(filepath.Join(root, "targets", name+".json"))
	if err != nil {
		return nil, err
	}
	var spec struct {
		Inherits  []string `json:"inherits"`
		BuildTags []string `json:"build-tags"`
	}
	if err := json.Unmarshal(src, &spec); err != nil {
		return nil, fmt.Errorf("targets/%s.json: %w", name, err)
	}
	var tags []string
	for _, p := range spec.Inherits {
		t, err := targetTags(root, p)
		if err != nil {
			return nil, err
		}
		tags = append(tags, t...)
	}
	return append(tags, spec.BuildTags...), nil
}

// stubSource returns the old device file without comments and function
// bodies. esp-svd-migrate type checks user code against it.
func stubSource(path string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok {
			fd.Body = nil
		}
	}
	var b bytes.Buffer
	if err := format.Node(&b, fset, f); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeGzip(path string, data []byte) error {
	var gz bytes.Buffer
	zw, err := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write(data); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, gz.Bytes(), 0o644)
}
