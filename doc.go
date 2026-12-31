package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/loader"
)

const usageDoc = `usage: tinygo doc [-target=<target>] [-all] [-short] [<pkg>] [<sym>[.<methodOrField>]]

Show the documentation for a package or symbol as TinyGo sees it for the
selected target. Packages load with the target build tags, so the machine
package shows the pins and peripherals of that board.

	tinygo doc -target=pico machine
	tinygo doc -target=pico machine.I2C0
	tinygo doc -target=pico machine.I2C.Configure
	tinygo doc -target=pico machine I2C.Configure`

// docPackage is a package loaded for tinygo doc.
type docPackage struct {
	fset       *token.FileSet
	doc        *doc.Package
	importPath string
	buf        bytes.Buffer
	all, short bool
}

// runDoc prints the documentation for args to w.
func runDoc(config *compileopts.Config, args []string, all, short bool, w io.Writer) error {
	candidates, err := docCandidates(args)
	if err != nil {
		return err
	}
	var loadErr, symErr error
	for _, c := range candidates {
		pkg, err := loadDocPackage(config, c.pkg)
		if err != nil {
			if c.pkg != "." || loadErr == nil {
				loadErr = err
			}
			continue
		}
		pkg.all, pkg.short = all, short
		if c.sym == "" {
			pkg.packageDoc()
		} else if !pkg.symbolDoc(c.sym) {
			if symErr == nil {
				symErr = fmt.Errorf("no symbol %s in package %s", c.sym, pkg.importPath)
			}
			continue
		}
		_, err = w.Write(pkg.buf.Bytes())
		return err
	}
	if symErr != nil {
		return symErr
	}
	return loadErr
}

type docCandidate struct {
	pkg, sym string
}

// docCandidates returns the possible package and symbol splits of args, with
// the longest package path first, like go doc.
func docCandidates(args []string) ([]docCandidate, error) {
	switch len(args) {
	case 0:
		return []docCandidate{{".", ""}}, nil
	case 2:
		return []docCandidate{{args[0], args[1]}}, nil
	case 1:
	default:
		return nil, errors.New("too many arguments")
	}
	arg := args[0]
	if arg == "." || arg == ".." || strings.HasSuffix(arg, "/") {
		return []docCandidate{{arg, ""}}, nil
	}
	slash := strings.LastIndex(arg, "/")
	candidates := []docCandidate{{arg, ""}}
	for i := len(arg) - 1; i > slash; i-- {
		if arg[i] == '.' && i > 0 {
			candidates = append(candidates, docCandidate{arg[:i], arg[i+1:]})
		}
	}
	if slash < 0 && !strings.HasPrefix(arg, ".") {
		candidates = append(candidates, docCandidate{".", arg})
	}
	return candidates, nil
}

func loadDocPackage(config *compileopts.Config, path string) (*docPackage, error) {
	cmd, err := loader.List(config, []string{"-e", "-json=ImportPath,Dir,GoFiles,CgoFiles,Error"}, []string{path})
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list %s: %s", path, strings.TrimSpace(stderr.String()))
	}
	var listed struct {
		ImportPath string
		Dir        string
		GoFiles    []string
		CgoFiles   []string
		Error      *struct{ Err string }
	}
	if err := json.Unmarshal(out, &listed); err != nil {
		return nil, fmt.Errorf("go list %s: %w", path, err)
	}
	if listed.Error != nil {
		return nil, errors.New(listed.Error.Err)
	}
	names := slices.Concat(listed.GoFiles, listed.CgoFiles)
	if len(names) == 0 {
		return nil, fmt.Errorf("no Go files in package %s", listed.ImportPath)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(fset, filepath.Join(listed.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	d, err := doc.NewFromFiles(fset, files, listed.ImportPath)
	if err != nil {
		return nil, err
	}
	return &docPackage{fset: fset, doc: d, importPath: listed.ImportPath}, nil
}

// match reports whether name matches the user input, ignoring case if the
// input is all lower case, like go doc.
func match(user, name string) bool {
	for _, r := range user {
		if unicode.IsUpper(r) {
			return user == name
		}
	}
	return strings.EqualFold(user, name)
}

func (p *docPackage) packageClause() {
	if p.short {
		return
	}
	fmt.Fprintf(&p.buf, "package %s // import %q\n\n", p.doc.Name, p.importPath)
}

func (p *docPackage) text(comment, prefix string) {
	pr := p.doc.Printer()
	pr.TextPrefix = prefix
	pr.TextCodePrefix = prefix + "    "
	pr.TextWidth = 80 - len(prefix)
	p.buf.Write(pr.Text(p.doc.Parser().Parse(comment)))
}

// emit prints a declaration followed by its indented doc comment.
func (p *docPackage) emit(comment string, node ast.Node) {
	p.buf.WriteString(p.format(node))
	p.buf.WriteByte('\n')
	if comment != "" {
		p.text(comment, "    ")
		p.buf.WriteByte('\n')
	}
}

func (p *docPackage) packageDoc() {
	p.packageClause()
	if !p.short && p.doc.Doc != "" {
		p.text(p.doc.Doc, "")
		p.buf.WriteByte('\n')
	}
	if !p.all || p.short {
		p.summary()
		return
	}
	p.section("CONSTANTS", len(p.doc.Consts) > 0)
	for _, v := range p.doc.Consts {
		p.emit(v.Doc, v.Decl)
	}
	p.section("VARIABLES", len(p.doc.Vars) > 0)
	for _, v := range p.doc.Vars {
		p.emit(v.Doc, v.Decl)
	}
	p.section("FUNCTIONS", len(p.doc.Funcs) > 0)
	for _, f := range p.doc.Funcs {
		p.emit(f.Doc, f.Decl)
	}
	p.section("TYPES", len(p.doc.Types) > 0)
	for _, t := range p.doc.Types {
		p.typeDoc(t)
	}
}

func (p *docPackage) section(name string, show bool) {
	if !show {
		return
	}
	if b := p.buf.Bytes(); len(b) > 0 && !bytes.HasSuffix(b, []byte("\n\n")) {
		p.buf.WriteByte('\n')
	}
	p.buf.WriteString(name + "\n\n")
}

func (p *docPackage) summary() {
	for _, v := range p.doc.Consts {
		p.line("", v.Decl)
	}
	for _, v := range p.doc.Vars {
		p.line("", v.Decl)
	}
	for _, f := range p.doc.Funcs {
		p.line("", f.Decl)
	}
	for _, t := range p.doc.Types {
		p.line("", typeSpec(t))
		for _, v := range t.Consts {
			p.line("    ", v.Decl)
		}
		for _, v := range t.Vars {
			p.line("    ", v.Decl)
		}
		for _, f := range t.Funcs {
			p.line("    ", f.Decl)
		}
	}
}

func (p *docPackage) line(indent string, node ast.Node) {
	p.buf.WriteString(indent + p.oneLine(node) + "\n")
}

// typeDoc prints a type with its doc comment and associated declarations.
func (p *docPackage) typeDoc(t *doc.Type) {
	decl := *t.Decl
	decl.Specs = []ast.Spec{typeSpec(t)}
	decl.Lparen, decl.Rparen = token.NoPos, token.NoPos
	p.emit(t.Doc, &decl)
	if !p.all {
		if len(t.Doc) == 0 {
			p.buf.WriteByte('\n')
		}
		for _, v := range t.Consts {
			p.line("", v.Decl)
		}
		for _, v := range t.Vars {
			p.line("", v.Decl)
		}
		for _, f := range t.Funcs {
			p.line("", f.Decl)
		}
		for _, f := range t.Methods {
			p.line("", f.Decl)
		}
		return
	}
	for _, v := range t.Consts {
		p.emit(v.Doc, v.Decl)
	}
	for _, v := range t.Vars {
		p.emit(v.Doc, v.Decl)
	}
	for _, f := range t.Funcs {
		p.emit(f.Doc, f.Decl)
	}
	for _, f := range t.Methods {
		p.emit(f.Doc, f.Decl)
	}
	if !bytes.HasSuffix(p.buf.Bytes(), []byte("\n\n")) {
		p.buf.WriteByte('\n')
	}
}

func typeSpec(t *doc.Type) *ast.TypeSpec {
	for _, spec := range t.Decl.Specs {
		if ts := spec.(*ast.TypeSpec); ts.Name.Name == t.Name {
			return ts
		}
	}
	return t.Decl.Specs[0].(*ast.TypeSpec)
}

// symbolDoc prints the doc for sym, which is a name or type.methodOrField.
// It reports whether anything matched.
func (p *docPackage) symbolDoc(sym string) bool {
	typeName, member, isMember := strings.Cut(sym, ".")
	p.packageClause()
	found := false
	if isMember {
		for _, t := range p.doc.Types {
			if match(typeName, t.Name) && p.memberDoc(t, member) {
				found = true
			}
		}
		return found
	}
	values := func(list []*doc.Value) {
		for _, v := range list {
			for _, name := range v.Names {
				if match(sym, name) {
					p.valueDoc(v)
					found = true
					break
				}
			}
		}
	}
	funcs := func(list []*doc.Func) {
		for _, f := range list {
			if match(sym, f.Name) {
				p.funcDoc(f)
				found = true
			}
		}
	}
	values(p.doc.Consts)
	values(p.doc.Vars)
	funcs(p.doc.Funcs)
	for _, t := range p.doc.Types {
		values(t.Consts)
		values(t.Vars)
		funcs(t.Funcs)
		if match(sym, t.Name) {
			if p.short {
				p.line("", typeSpec(t))
			} else {
				p.typeDoc(t)
			}
			found = true
		}
	}
	if !found {
		for _, t := range p.doc.Types {
			if p.memberDoc(t, sym) {
				found = true
			}
		}
	}
	return found
}

func (p *docPackage) valueDoc(v *doc.Value) {
	if p.short {
		p.line("", v.Decl)
		return
	}
	p.emit(v.Doc, v.Decl)
}

func (p *docPackage) funcDoc(f *doc.Func) {
	if p.short {
		p.line("", f.Decl)
		return
	}
	p.emit(f.Doc, f.Decl)
}

// memberDoc prints the method or field name of t. It reports whether it found
// one.
func (p *docPackage) memberDoc(t *doc.Type, name string) bool {
	found := false
	for _, f := range t.Methods {
		if match(name, f.Name) {
			p.funcDoc(f)
			found = true
		}
	}
	var fields *ast.FieldList
	kind := ""
	switch typ := typeSpec(t).Type.(type) {
	case *ast.StructType:
		fields, kind = typ.Fields, "struct"
	case *ast.InterfaceType:
		fields, kind = typ.Methods, "interface"
	}
	if fields == nil {
		return found
	}
	for _, field := range fields.List {
		for _, ident := range field.Names {
			if !match(name, ident.Name) {
				continue
			}
			found = true
			if p.short {
				p.buf.WriteString(ident.Name + " " + p.fieldType(field, kind) + "\n")
				continue
			}
			fmt.Fprintf(&p.buf, "type %s %s {\n", t.Name, kind)
			if field.Doc != nil {
				for line := range strings.SplitSeq(strings.TrimSuffix(field.Doc.Text(), "\n"), "\n") {
					p.buf.WriteString(strings.TrimRight("\t// "+line, " ") + "\n")
				}
			}
			p.buf.WriteString("\t" + ident.Name + p.fieldType(field, kind))
			if field.Comment != nil {
				p.buf.WriteString(" // " + strings.TrimSpace(field.Comment.Text()))
			}
			p.buf.WriteString("\n}\n\n")
		}
	}
	return found
}

func (p *docPackage) fieldType(field *ast.Field, kind string) string {
	s := p.format(field.Type)
	if kind == "interface" {
		return strings.TrimPrefix(s, "func")
	}
	return " " + s
}

// format prints node with the comments that belong to it.
func (p *docPackage) format(node ast.Node) string {
	switch n := node.(type) {
	case *ast.GenDecl:
		decl := *n
		decl.Doc = nil
		node = &decl
	case *ast.FuncDecl:
		decl := *n
		decl.Doc, decl.Body = nil, nil
		node = &decl
	}
	var buf bytes.Buffer
	var err error
	if comments := nodeComments(node); len(comments) > 0 {
		err = format.Node(&buf, p.fset, &printer.CommentedNode{Node: node, Comments: comments})
	} else {
		err = format.Node(&buf, p.fset, node)
	}
	if err != nil {
		return fmt.Sprintf("<%v>", err)
	}
	return buf.String()
}

// nodeComments returns the line and field comments inside node. Doc comments
// of the node itself are left out since they are printed as text.
func nodeComments(node ast.Node) []*ast.CommentGroup {
	if _, ok := node.(*ast.GenDecl); !ok {
		return nil
	}
	var comments []*ast.CommentGroup
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			if n.Doc != nil {
				comments = append(comments, n.Doc)
			}
			if n.Comment != nil {
				comments = append(comments, n.Comment)
			}
		case *ast.TypeSpec:
			if n.Comment != nil {
				comments = append(comments, n.Comment)
			}
		case *ast.Field:
			if n.Doc != nil {
				comments = append(comments, n.Doc)
			}
			if n.Comment != nil {
				comments = append(comments, n.Comment)
			}
		}
		return true
	})
	return comments
}

// oneLine returns a one line summary of node, like go doc.
func (p *docPackage) oneLine(node ast.Node) string {
	switch n := node.(type) {
	case *ast.FuncDecl:
		decl := *n
		decl.Doc, decl.Body = nil, nil
		return collapse(p.formatPlain(&decl))
	case *ast.TypeSpec:
		spec := *n
		spec.Doc, spec.Comment = nil, nil
		switch n.Type.(type) {
		case *ast.StructType:
			spec.Type = &ast.Ident{Name: "struct{ ... }"}
		case *ast.InterfaceType:
			spec.Type = &ast.Ident{Name: "interface{ ... }"}
		}
		return collapse(p.formatPlain(&ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&spec}}))
	case *ast.GenDecl:
		if len(n.Specs) == 0 {
			return ""
		}
		spec, ok := n.Specs[0].(*ast.ValueSpec)
		if !ok {
			return ""
		}
		s := n.Tok.String() + " " + spec.Names[0].Name
		if spec.Type != nil {
			s += " " + collapse(p.formatPlain(spec.Type))
		}
		if len(spec.Values) > 0 {
			v := p.formatPlain(spec.Values[0])
			if first, _, multi := strings.Cut(v, "\n"); multi {
				v = first + " ..."
				if strings.HasSuffix(first, "{") {
					v += " }"
				}
			}
			s += " = " + v
		}
		if len(n.Specs) > 1 || len(spec.Names) > 1 {
			s += " ..."
		}
		return s
	default:
		return collapse(p.formatPlain(node))
	}
}

func (p *docPackage) formatPlain(node ast.Node) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, p.fset, node); err != nil {
		return fmt.Sprintf("<%v>", err)
	}
	return buf.String()
}

// collapse joins a multi line declaration into one line.
func collapse(s string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	s = strings.Join(lines, " ")
	s = strings.ReplaceAll(s, "( ", "(")
	s = strings.ReplaceAll(s, ", )", ")")
	return s
}
