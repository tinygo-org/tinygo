// esp-svd-migrate renames references to the device/esp package after TinyGo
// changed the source of its Espressif SVD files from cmsis-svd to
// tinygo-org/esp32-svd.
//
// Usage:
//
//	esp-svd-migrate -chip=esp32c3 [-w] [path ...]
//	esp-svd-migrate -chip=esp32c3 -rules
//
// A path is a Go file, a directory, or a directory followed by /... for all
// directories below it. As with the go command, a directory path skips files
// whose names start with . or _, and /... also skips vendor and testdata
// directories and directories whose names start with . or _.
// Without -w, esp-svd-migrate lists the files it would change. -rules prints
// the rules for the chip in gofmt -r syntax.
//
// The rules match each identifier of the old device/esp to the new one by
// register address and field mask. They rename constants, peripherals and
// types (esp.OLD), registers and Set/Get methods (x.OLD), and registers that
// moved into an array, such as x.T0CONFIG to x.T[0].CONFIG.
//
// A method rename applies both to direct calls and to method values.
//
// Some names change differently for different types, such as INT_ENA. For
// these, esp-svd-migrate type checks the package against the old device/esp
// and uses the type of the receiver. gofmt -r has no form for such a rule, so
// -rules leaves it out.
//
// A file is changed only if its build constraint allows the chip. If the file
// also builds for another chip and that chip renames an identifier
// differently, esp-svd-migrate reports a conflict and does not change it.
package main

//go:generate go run ./internal/gentable -tinygo ../.. -o data

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"embed"
	"flag"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"
)

//go:embed data
var data embed.FS

// A rule rewrites a selector expression that matches pattern. A rule with a
// type applies only if the wildcard x has that type from the old device/esp.
type rule struct {
	kind        string // "rule", "keep", "none", "ambiguous" or "call"
	typ         string
	pattern     ast.Expr
	replacement ast.Expr
	text        string
}

// order sorts the rules for one name: rules without a wildcard first, then
// rules with a type, then other rules.
func (r *rule) order() int {
	switch {
	case !hasWildcard(r.pattern):
		return 0
	case r.typ != "":
		return 1
	case r.kind != "ambiguous":
		return 2
	}
	return 3
}

// ruleSet holds the rules of one chip, by the last name in the pattern.
type ruleSet map[string][]*rule

var (
	chipFlag  = flag.String("chip", "", "chip to migrate, such as esp32c3 (required)")
	writeFlag = flag.Bool("w", false, "write the result to the files")
	rulesFlag = flag.Bool("rules", false, "print the rules for the chip in gofmt -r syntax")
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: esp-svd-migrate -chip=<chip> [-w] [path ...]")
		fmt.Fprintln(os.Stderr, "       esp-svd-migrate -chip=<chip> -rules")
		flag.PrintDefaults()
	}
	flag.Parse()
	all, err := loadRules()
	if err != nil {
		fatal(err)
	}
	chips := make([]string, 0, len(all))
	for c := range all {
		chips = append(chips, c)
	}
	sort.Strings(chips)
	if all[*chipFlag] == nil {
		fmt.Fprintf(os.Stderr, "esp-svd-migrate: -chip must be one of: %s\n", strings.Join(chips, ", "))
		os.Exit(2)
	}
	if *rulesFlag {
		printRules(all[*chipFlag])
		return
	}
	paths := flag.Args()
	if len(paths) == 0 {
		paths = []string{"."}
	}
	m := &migrator{chip: *chipFlag, all: all, dirs: map[string][]string{}}
	if m.tags, m.chips, err = loadTags(m.chip); err != nil {
		fatal(err)
	}
	if err := m.loadStub(); err != nil {
		fatal(err)
	}
	for _, p := range paths {
		if err := m.walk(p); err != nil {
			fatal(err)
		}
	}
	for _, dir := range m.order {
		if err := m.dir(m.dirs[dir]); err != nil {
			fatal(err)
		}
	}
	if m.problems > 0 {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "esp-svd-migrate:", err)
	os.Exit(1)
}

func readGzip(name string) ([]byte, error) {
	b, err := data.ReadFile(name)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

func loadRules() (map[string]ruleSet, error) {
	table, err := readGzip("data/renames.tsv.gz")
	if err != nil {
		return nil, err
	}
	zr := bytes.NewReader(table)
	all := map[string]ruleSet{}
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			return nil, fmt.Errorf("bad rule %q", line)
		}
		pat, err := parser.ParseExpr(f[3])
		if err != nil {
			return nil, fmt.Errorf("bad pattern %q: %w", f[3], err)
		}
		r := &rule{kind: f[1], typ: f[2], pattern: pat, text: f[3]}
		if f[4] != "" {
			r.replacement, err = parser.ParseExpr(f[4])
			if err != nil {
				return nil, fmt.Errorf("bad replacement %q: %w", f[4], err)
			}
			r.text += " -> " + f[4]
		}
		if all[f[0]] == nil {
			all[f[0]] = ruleSet{}
		}
		name := lastName(pat)
		all[f[0]][name] = append(all[f[0]][name], r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for _, rs := range all {
		for _, list := range rs {
			sort.SliceStable(list, func(i, j int) bool {
				return list[i].order() < list[j].order()
			})
		}
	}
	return all, nil
}

func printRules(rs ruleSet) {
	var lines []string
	for _, list := range rs {
		for _, r := range list {
			// gofmt -r has no way to express a rule for one type.
			if r.kind == "rule" && r.typ == "" {
				lines = append(lines, r.text)
			}
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Println(l)
	}
}

// lastName returns the selector name at the end of a pattern, ignoring a
// trailing index or call: x.A.B, x.A.B[i] and x.A.B(v) all return B.
func lastName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return lastName(e.X)
	case *ast.CallExpr:
		return lastName(e.Fun)
	case *ast.Ident:
		return e.Name
	}
	return ""
}

func isWildcard(id *ast.Ident) bool {
	return len(id.Name) == 1 && id.Name[0] >= 'a' && id.Name[0] <= 'z'
}

func hasWildcard(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && isWildcard(id) {
			found = true
		}
		return true
	})
	return found
}

type migrator struct {
	chip     string
	tags     map[string]bool // build tags of the TinyGo target of chip
	chips    map[string]bool // every chip in tags.tsv, with or without rules
	all      map[string]ruleSet
	stub     *types.Package
	volatile *types.Package
	problems int
	dirs     map[string][]string
	order    []string
}

// walk collects the Go files of a path by directory.
func (m *migrator) walk(path string) error {
	add := func(p string) {
		dir := filepath.Dir(p)
		if _, ok := m.dirs[dir]; !ok {
			m.order = append(m.order, dir)
		}
		m.dirs[dir] = append(m.dirs[dir], p)
	}
	if dir, ok := strings.CutSuffix(path, "/..."); ok {
		return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != dir && skipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if goFile(d.Name()) {
				add(p)
			}
			return nil
		})
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		add(path)
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && goFile(e.Name()) {
			add(filepath.Join(path, e.Name()))
		}
	}
	return nil
}

// skipDir reports whether the go command skips a directory for ./... patterns.
func skipDir(name string) bool {
	return name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// goFile reports whether the go command reads a file as Go source.
func goFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

func (m *migrator) report(fset *token.FileSet, pos token.Pos, format string, args ...any) {
	m.problems++
	fmt.Fprintf(os.Stderr, "%s: %s\n", fset.Position(pos), fmt.Sprintf(format, args...))
}

// importer provides the old device/esp of the chip and runtime/volatile to the
// type checker. Other imports fail, and the type checker continues without
// them.
func (m *migrator) Import(path string) (*types.Package, error) {
	switch path {
	case "device/esp":
		return m.stub, nil
	case "runtime/volatile":
		return m.volatile, nil
	case "unsafe":
		return types.Unsafe, nil
	}
	return nil, fmt.Errorf("not loaded")
}

const volatileSrc = `package volatile
type Register8 struct{ Reg uint8 }
type Register16 struct{ Reg uint16 }
type Register32 struct{ Reg uint32 }
type Register64 struct{ Reg uint64 }
func (r *Register8) Get() uint8
func (r *Register8) Set(v uint8)
func (r *Register8) SetBits(v uint8)
func (r *Register8) ClearBits(v uint8)
func (r *Register8) HasBits(v uint8) bool
func (r *Register16) Get() uint16
func (r *Register16) Set(v uint16)
func (r *Register16) SetBits(v uint16)
func (r *Register16) ClearBits(v uint16)
func (r *Register16) HasBits(v uint16) bool
func (r *Register32) Get() uint32
func (r *Register32) Set(v uint32)
func (r *Register32) SetBits(v uint32)
func (r *Register32) ClearBits(v uint32)
func (r *Register32) HasBits(v uint32) bool
func (r *Register64) Get() uint64
func (r *Register64) Set(v uint64)
func (r *Register64) SetBits(v uint64)
func (r *Register64) ClearBits(v uint64)
func (r *Register64) HasBits(v uint64) bool
func LoadUint8(p *uint8) uint8
func LoadUint16(p *uint16) uint16
func LoadUint32(p *uint32) uint32
func LoadUint64(p *uint64) uint64
func StoreUint8(p *uint8, v uint8)
func StoreUint16(p *uint16, v uint16)
func StoreUint32(p *uint32, v uint32)
func StoreUint64(p *uint64, v uint64)
`

// loadStub type checks the old device/esp of the chip.
func (m *migrator) loadStub() error {
	fset := token.NewFileSet()
	quiet := func(error) {}
	vf, err := parser.ParseFile(fset, "volatile.go", volatileSrc, 0)
	if err != nil {
		return err
	}
	vc := types.Config{Error: quiet}
	m.volatile, _ = vc.Check("runtime/volatile", fset, []*ast.File{vf}, nil)
	src, err := readGzip("data/stub-" + m.chip + ".go.gz")
	if err != nil {
		return err
	}
	sf, err := parser.ParseFile(fset, "esp.go", src, 0)
	if err != nil {
		return err
	}
	sc := types.Config{Error: quiet, Importer: importerFunc(func(path string) (*types.Package, error) {
		switch path {
		case "runtime/volatile":
			return m.volatile, nil
		case "unsafe":
			return types.Unsafe, nil
		}
		return importer.Default().Import(path)
	})}
	m.stub, _ = sc.Check("device/esp", fset, []*ast.File{sf}, nil)
	return nil
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// dir type checks the files of one directory for the chip, then rewrites the
// files that import device/esp.
func (m *migrator) dir(paths []string) error {
	fset := token.NewFileSet()
	pkgs := map[string][]*ast.File{}
	var targets []*ast.File
	names := map[*ast.File]string{}
	for _, path := range paths {
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		// Rewrite every file that can build for the chip, but type check
		// only the files that the chip target builds, plus those files.
		target := espImport(f) != "" && contains(m.fileChips(f), m.chip)
		if !target && !m.buildsWithTags(f) {
			continue
		}
		pkgs[f.Name.Name] = append(pkgs[f.Name.Name], f)
		names[f] = path
		if target {
			targets = append(targets, f)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	for name, files := range pkgs {
		conf := types.Config{Importer: m, Error: func(error) {}, Sizes: types.SizesFor("gc", "arm")}
		conf.Check(name, fset, files, info)
	}
	for _, f := range targets {
		if err := m.rewriteFile(fset, f, names[f], info); err != nil {
			return err
		}
	}
	return nil
}

func espImport(f *ast.File) string {
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "device/esp" {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return "esp"
		}
	}
	return ""
}

func (m *migrator) rewriteFile(fset *token.FileSet, f *ast.File, path string, info *types.Info) error {
	espName := espImport(f)
	var others []string
	for _, c := range m.fileChips(f) {
		if c != m.chip {
			others = append(others, c)
		}
	}
	// The rewrite replaces inner expressions before outer ones. orig maps a
	// replacement back to the expression that the type checker saw.
	orig := map[ast.Expr]ast.Expr{}
	typeOf := func(e ast.Expr) types.Type {
		if o, ok := orig[e]; ok {
			e = o
		}
		return info.Types[e].Type
	}
	changed := false
	// apply returns the replacement of e, or nil if e does not change.
	apply := func(e ast.Expr) ast.Expr {
		res, r := m.rewrite(m.chip, e, espName, typeOf)
		if r == nil {
			return nil
		}
		switch r.kind {
		case "keep":
			return nil
		case "none":
			m.report(fset, e.Pos(), "%s has no equivalent in esp32-svd for %s", exprText(e), m.chip)
			return nil
		case "ambiguous":
			m.report(fset, e.Pos(), "%s depends on the type of the receiver for %s, rename it by hand", exprText(e), m.chip)
			return nil
		case "call":
			m.report(fset, e.Pos(), "%s takes an index in esp32-svd for %s (%s), rewrite it by hand", exprText(e), m.chip, r.text)
			return nil
		}
		for _, o := range others {
			ores, orule := m.rewrite(o, e, espName, typeOf)
			if orule == nil || orule.kind != "rule" || exprText(ores) != exprText(res) {
				m.report(fset, e.Pos(), "%s: %s renames it to %s, but the file also builds for %s, rename it by hand", exprText(e), m.chip, exprText(res), o)
				return nil
			}
		}
		orig[res] = e
		changed = true
		return res
	}
	astutil.Apply(f, nil, func(c *astutil.Cursor) bool {
		switch e := c.Node().(type) {
		case *ast.SelectorExpr:
			// The call rewrites the method that it calls.
			if _, ok := c.Parent().(*ast.CallExpr); ok && c.Name() == "Fun" {
				return true
			}
			if res := apply(e); res != nil {
				c.Replace(res)
			}
		case *ast.IndexExpr:
			if res := apply(e); res != nil {
				c.Replace(res)
			}
		case *ast.CallExpr:
			// A rule for the whole call adds an index argument.
			if res := apply(e); res != nil {
				c.Replace(res)
				return true
			}
			if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
				if res := apply(sel); res != nil {
					e.Fun = res
				}
			}
		}
		return true
	})
	if !changed {
		return nil
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return err
	}
	if !*writeFlag {
		fmt.Println(path)
		return nil
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// rewrite applies the first matching rule of a chip to e. It returns the
// replacement and the rule, or a nil rule if no rule matches.
func (m *migrator) rewrite(chip string, e ast.Expr, espName string, typeOf func(ast.Expr) types.Type) (ast.Expr, *rule) {
	for _, r := range m.all[chip][lastName(e)] {
		// A rule for a call also matches a method value, which the
		// rule cannot rewrite.
		pat := r.pattern
		if c, ok := pat.(*ast.CallExpr); ok {
			if _, ok := e.(*ast.CallExpr); !ok {
				pat = c.Fun
			}
		}
		binds := map[string]ast.Expr{}
		if !match(pat, e, espName, binds) {
			continue
		}
		if x, ok := binds["x"]; ok {
			t := typeOf(x)
			// x must be a device/esp value. A package name, such as
			// machine in machine.GPIO1, has no type.
			if _, ok := x.(*ast.Ident); ok && t == nil {
				continue
			}
			if t != nil && t != types.Typ[types.Invalid] && espTypeName(t) == "" {
				continue
			}
			if r.typ != "" && espTypeName(t) != r.typ {
				continue
			}
			// If the old device/esp type of x has no such member, the
			// name is already new, for example from the run for another
			// chip on a shared file.
			if espTypeName(t) != "" && !hasMember(t, wildcardMember(r.pattern)) {
				continue
			}
		}
		if pat != r.pattern {
			return nil, &rule{kind: "call", text: r.text}
		}
		if r.kind != "rule" {
			return nil, r
		}
		return subst(r.replacement, e, espName, binds), r
	}
	return nil, nil
}

// wildcardMember returns the name that the pattern selects on the wildcard x,
// such as T0CONFIG in x.T0CONFIG or CH in x.CH[i].SetCONF0.
func wildcardMember(pat ast.Expr) string {
	name := ""
	ast.Inspect(pat, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok && id.Name == "x" {
				name = s.Sel.Name
			}
		}
		return name == ""
	})
	return name
}

func hasMember(t types.Type, name string) bool {
	if name == "" {
		return true
	}
	var pkg *types.Package
	if n, ok := deref(t).(*types.Named); ok {
		pkg = n.Obj().Pkg()
	}
	obj, _, _ := types.LookupFieldOrMethod(t, true, pkg, name)
	return obj != nil
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// espTypeName returns the name of a device/esp type, or of the type that a
// pointer points to.
func espTypeName(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "device/esp" {
		return ""
	}
	return n.Obj().Name()
}

// match reports whether e matches the pattern. A one-letter lower-case
// identifier in the pattern matches any expression, as in gofmt -r. The
// identifier esp matches the name under which the file imports device/esp.
func match(pat, e ast.Expr, espName string, binds map[string]ast.Expr) bool {
	switch p := pat.(type) {
	case *ast.Ident:
		if isWildcard(p) {
			if b, ok := binds[p.Name]; ok {
				return exprText(b) == exprText(e)
			}
			binds[p.Name] = e
			return true
		}
		id, ok := e.(*ast.Ident)
		if !ok {
			return false
		}
		if p.Name == "esp" {
			return id.Name == espName
		}
		return id.Name == p.Name
	case *ast.SelectorExpr:
		s, ok := e.(*ast.SelectorExpr)
		return ok && s.Sel.Name == p.Sel.Name && match(p.X, s.X, espName, binds)
	case *ast.IndexExpr:
		s, ok := e.(*ast.IndexExpr)
		return ok && match(p.X, s.X, espName, binds) && match(p.Index, s.Index, espName, binds)
	case *ast.BasicLit:
		s, ok := e.(*ast.BasicLit)
		return ok && s.Kind == p.Kind && s.Value == p.Value
	case *ast.CallExpr:
		s, ok := e.(*ast.CallExpr)
		if !ok || s.Ellipsis.IsValid() || len(s.Args) != len(p.Args) || !match(p.Fun, s.Fun, espName, binds) {
			return false
		}
		for i := range p.Args {
			if !match(p.Args[i], s.Args[i], espName, binds) {
				return false
			}
		}
		return true
	}
	return false
}

// subst builds the replacement for the expression orig, with the expressions
// bound to wildcards. New nodes take the position of orig, so go/printer
// keeps the comments before orig in front of the replacement.
func subst(rep, orig ast.Expr, espName string, binds map[string]ast.Expr) ast.Expr {
	pos := orig.Pos()
	ident := func(name string) *ast.Ident { return &ast.Ident{Name: name, NamePos: pos} }
	switch r := rep.(type) {
	case *ast.Ident:
		if b, ok := binds[r.Name]; ok && isWildcard(r) {
			return b
		}
		if r.Name == "esp" {
			return ident(espName)
		}
		return ident(r.Name)
	case *ast.SelectorExpr:
		return &ast.SelectorExpr{X: subst(r.X, orig, espName, binds), Sel: ident(r.Sel.Name)}
	case *ast.IndexExpr:
		return &ast.IndexExpr{X: subst(r.X, orig, espName, binds), Lbrack: pos, Index: subst(r.Index, orig, espName, binds), Rbrack: pos}
	case *ast.BasicLit:
		return &ast.BasicLit{Kind: r.Kind, Value: r.Value, ValuePos: pos}
	case *ast.CallExpr:
		c := &ast.CallExpr{Fun: subst(r.Fun, orig, espName, binds), Lparen: pos, Rparen: pos}
		for _, a := range r.Args {
			c.Args = append(c.Args, subst(a, orig, espName, binds))
		}
		return c
	}
	return rep
}

func exprText(e ast.Expr) string {
	if e == nil {
		return ""
	}
	var b bytes.Buffer
	format.Node(&b, token.NewFileSet(), e)
	return b.String()
}

// buildsWithTags reports whether the build constraint of f is true with the
// build tags of the chip target.
func (m *migrator) buildsWithTags(f *ast.File) bool {
	expr := buildConstraint(f)
	if expr == nil {
		return true
	}
	return expr.Eval(func(tag string) bool { return m.tags[tag] })
}

func buildConstraint(f *ast.File) constraint.Expr {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if constraint.IsGoBuild(c.Text) {
				expr, _ := constraint.Parse(c.Text)
				return expr
			}
		}
	}
	return nil
}

// loadTags returns the build tags of the target of chip, and the set of all
// chips in tags.tsv.
func loadTags(chip string) (map[string]bool, map[string]bool, error) {
	b, err := data.ReadFile("data/tags.tsv")
	if err != nil {
		return nil, nil, err
	}
	set := map[string]bool{chip: true}
	chips := map[string]bool{chip: true}
	for _, line := range strings.Split(string(b), "\n") {
		name, tags, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(name, "#") {
			continue
		}
		chips[name] = true
		if name == chip {
			set = map[string]bool{}
			for _, t := range strings.Fields(tags) {
				set[t] = true
			}
		}
	}
	return set, chips, nil
}

// fileChips returns the chips with rules that the build constraint of f
// allows. A chip tag is true for its own chip and false for the others. Other
// tags can be either. A file without a chip tag in its constraint builds for
// any chip, so it is only checked for the chip on the command line.
func (m *migrator) fileChips(f *ast.File) []string {
	expr := buildConstraint(f)
	if expr == nil {
		return []string{m.chip}
	}
	hasChip := false
	expr.Eval(func(tag string) bool {
		hasChip = hasChip || m.chips[tag]
		return false
	})
	if !hasChip {
		return []string{m.chip}
	}
	var chips []string
	for chip := range m.all {
		if satisfiable(expr, chip, m.chips) {
			chips = append(chips, chip)
		}
	}
	sort.Strings(chips)
	return chips
}

func satisfiable(expr constraint.Expr, chip string, chips map[string]bool) bool {
	tags := map[string]bool{}
	var search func() bool
	search = func() bool {
		value, tag := evalPartial(expr, func(tag string) (bool, bool) {
			if chips[tag] {
				return tag == chip, true
			}
			value, set := tags[tag]
			return value, set
		})
		if tag == "" {
			return value
		}
		tags[tag] = false
		found := search()
		if !found {
			tags[tag] = true
			found = search()
		}
		delete(tags, tag)
		return found
	}
	return search()
}

// evalPartial returns either a known value or the name of a tag still needed.
func evalPartial(expr constraint.Expr, lookup func(string) (bool, bool)) (bool, string) {
	binary := func(left, right constraint.Expr, stop bool) (bool, string) {
		lv, lt := evalPartial(left, lookup)
		if lt == "" && lv == stop {
			return stop, ""
		}
		rv, rt := evalPartial(right, lookup)
		if rt == "" && rv == stop {
			return stop, ""
		}
		if lt != "" {
			return false, lt
		}
		return rv, rt
	}
	switch x := expr.(type) {
	case *constraint.TagExpr:
		if value, set := lookup(x.Tag); set {
			return value, ""
		}
		return false, x.Tag
	case *constraint.NotExpr:
		value, tag := evalPartial(x.X, lookup)
		return !value, tag
	case *constraint.AndExpr:
		return binary(x.X, x.Y, false)
	case *constraint.OrExpr:
		return binary(x.X, x.Y, true)
	default:
		panic("unknown build constraint")
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
