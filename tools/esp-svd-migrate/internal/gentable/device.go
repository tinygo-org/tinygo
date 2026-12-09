package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	goconstant "go/constant"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// A device describes the Go identifiers in one generated device/esp file.
type device struct {
	peripherals []*peripheral
	types       map[string]*typeInfo
	constants   []constant
	irqs        map[string]uint64 // interrupt number of each IRQ_ constant
}

type peripheral struct {
	name string
	typ  string
	base uint64
}

// typeInfo lists the registers and Set/Get methods that a selector path can
// reach from a value of a struct type.
type typeInfo struct {
	name    string
	members []member
	elems   []member // indexed methods for each element of a register array
}

// A member is a register or a method, reached by a selector path such as
// "INT_ENA", "T[0].CONFIG" or "CH[3].SetCONF0_PARA_UP".
type member struct {
	path    string
	offset  uint64 // offset of the register from the start of the struct
	mask    uint64 // bit mask of a method, 0 for a register
	method  string // "Set", "Get", or "" for a register
	indexed bool   // method takes a register array index
	elem    int    // register array element that an elems member accesses
}

type constant struct {
	name       string
	peripheral string // peripheral named in the "Constants for" header
	register   string // register as written in the header, such as "CH.CONF0"
	kind       string // "pos", "msk", "bit" or "enum"
	field      string // constant name without the kind suffix
	mask       uint64 // bit mask of the field
	value      uint64
}

// leaf is a register found while walking a struct type.
type leaf struct {
	path   string
	offset uint64
	holder string // struct type that declares the register field
	field  string // register field name in the holder
	index  int    // element index for register arrays, or -1
}

const volatileSrc = `package volatile
type Register8 struct{ Reg uint8 }
type Register16 struct{ Reg uint16 }
type Register32 struct{ Reg uint32 }
type Register64 struct{ Reg uint64 }
func LoadUint8(p *uint8) uint8 { return 0 }
func LoadUint16(p *uint16) uint16 { return 0 }
func LoadUint32(p *uint32) uint32 { return 0 }
func LoadUint64(p *uint64) uint64 { return 0 }
func StoreUint8(p *uint8, v uint8) {}
func StoreUint16(p *uint16, v uint16) {}
func StoreUint32(p *uint32, v uint32) {}
func StoreUint64(p *uint64, v uint64) {}
`

type stubImporter struct{ volatile *types.Package }

func (m stubImporter) Import(path string) (*types.Package, error) {
	switch path {
	case "runtime/volatile":
		return m.volatile, nil
	case "unsafe":
		return types.Unsafe, nil
	}
	return importer.Default().Import(path)
}

var (
	peripheralRe = regexp.MustCompile(`\(\*(\w+)\)\(unsafe\.Pointer\(uintptr\((0x[0-9a-fA-F]+)\)\)\)`)
	clearMaskRe  = regexp.MustCompile(`&\^\((0x[0-9a-fA-F]+)\)`)
	readMaskRe   = regexp.MustCompile(`\)\s*&\s*(0x[0-9a-fA-F]+)`)
	regAccessRe  = regexp.MustCompile(`&o\.(\w+)(\[idx\])?\.Reg`)
)

// readDevice parses and type checks a generated device file. The 32-bit gc
// sizes give the same struct layout as TinyGo for these targets.
func readDevice(path string) (*device, error) {
	fset := token.NewFileSet()
	vf, err := parser.ParseFile(fset, "volatile.go", volatileSrc, 0)
	if err != nil {
		return nil, err
	}
	conf := types.Config{Error: func(error) {}}
	vol, _ := conf.Check("runtime/volatile", fset, []*ast.File{vf}, nil)

	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	sizes := types.SizesFor("gc", "arm")
	tc := types.Config{Importer: stubImporter{vol}, Sizes: sizes, Error: func(error) {}}
	pkg, _ := tc.Check("esp", fset, []*ast.File{f}, nil)

	d := &device{types: map[string]*typeInfo{}}

	// Peripheral variables: X = (*T)(unsafe.Pointer(uintptr(0x...))).
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			if len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			m := peripheralRe.FindStringSubmatch(nodeString(fset, vs.Values[0]))
			if m == nil {
				continue
			}
			base, _ := strconv.ParseUint(m[2], 0, 64)
			d.peripherals = append(d.peripherals, &peripheral{name: vs.Names[0].Name, typ: m[1], base: base})
		}
	}

	// Set and Get methods, by receiver type and register field.
	type method struct {
		name, kind string
		mask       uint64
	}
	methods := map[string]map[string][]method{}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
			continue
		}
		star, ok := fd.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		kind := fd.Name.Name[:3]
		if kind != "Set" && kind != "Get" {
			continue
		}
		body := nodeString(fset, fd.Body)
		ra := regAccessRe.FindStringSubmatch(body)
		if ra == nil {
			continue
		}
		mask := uint64(0xffffffff)
		if mm := clearMaskRe.FindStringSubmatch(body); mm != nil {
			mask, _ = strconv.ParseUint(mm[1], 0, 64)
		} else if mm := readMaskRe.FindStringSubmatch(body); mm != nil {
			mask, _ = strconv.ParseUint(mm[1], 0, 64)
		}
		recv := star.X.(*ast.Ident).Name
		if methods[recv] == nil {
			methods[recv] = map[string][]method{}
		}
		methods[recv][ra[1]] = append(methods[recv][ra[1]], method{fd.Name.Name, kind, mask})
	}

	// Registers and methods reachable from each struct type.
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		var leaves []leaf
		walkStruct(sizes, st, name, "", 0, &leaves)
		ti := &typeInfo{name: name}
		for _, l := range leaves {
			ti.members = append(ti.members, member{path: l.path, offset: l.offset})
			prefix := ""
			if i := strings.LastIndexByte(l.path, '.'); i >= 0 {
				prefix = l.path[:i+1]
			}
			for _, m := range methods[l.holder][l.field] {
				mb := member{path: prefix + m.name, offset: l.offset, mask: m.mask, method: m.kind, indexed: l.index >= 0}
				if l.index >= 0 {
					mb.elem = l.index
					ti.elems = append(ti.elems, mb)
				}
				// Methods of a register array take an index, so the
				// path of element 0 represents them.
				if l.index <= 0 {
					ti.members = append(ti.members, mb)
				}
			}
		}
		d.types[name] = ti
	}

	d.irqs = map[string]uint64{}
	for _, name := range pkg.Scope().Names() {
		c, ok := pkg.Scope().Lookup(name).(*types.Const)
		if !ok || !strings.HasPrefix(name, "IRQ_") || name == "IRQ_max" {
			continue
		}
		if v, ok := goconstant.Uint64Val(c.Val()); ok {
			d.irqs[name] = v
		}
	}

	d.constants, err = readConstants(path)
	return d, err
}

// walkStruct appends every volatile register in st to leaves.
func walkStruct(sizes types.Sizes, st *types.Struct, holder, prefix string, base int64, leaves *[]leaf) {
	var fields []*types.Var
	for i := 0; i < st.NumFields(); i++ {
		fields = append(fields, st.Field(i))
	}
	offs := sizes.Offsetsof(fields)
	for i, fv := range fields {
		if fv.Name() == "_" {
			continue
		}
		walkField(sizes, fv.Type(), holder, fv.Name(), prefix+fv.Name(), base+offs[i], -1, leaves)
	}
}

func walkField(sizes types.Sizes, t types.Type, holder, field, path string, off int64, index int, leaves *[]leaf) {
	switch u := t.(type) {
	case *types.Array:
		es := sizes.Sizeof(u.Elem())
		for i := int64(0); i < u.Len(); i++ {
			walkField(sizes, u.Elem(), holder, field, fmt.Sprintf("%s[%d]", path, i), off+i*es, int(i), leaves)
		}
	case *types.Named:
		if u.Obj().Pkg() != nil && u.Obj().Pkg().Path() == "runtime/volatile" {
			*leaves = append(*leaves, leaf{path: path, offset: uint64(off), holder: holder, field: field, index: index})
			return
		}
		if st, ok := u.Underlying().(*types.Struct); ok {
			walkStruct(sizes, st, u.Obj().Name(), path+".", off, leaves)
		}
	}
}

var (
	constHeaderRe = regexp.MustCompile(`^// Constants for (\w+)`)
	regHeaderRe   = regexp.MustCompile(`^\t// ([A-Za-z0-9_.]+)(:|$)`)
	constRe       = regexp.MustCompile(`^\t(\w+) = (0x[0-9a-fA-F]+)$`)
)

// readConstants reads the constant blocks of a generated file. Each register
// starts with a comment that names it, directly after "const(" or a blank line.
func readConstants(path string) ([]constant, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []constant
	var periph, reg, field string
	var fieldMask uint64
	startOfReg := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := constHeaderRe.FindStringSubmatch(line); m != nil {
			periph, reg, field = m[1], "", ""
			continue
		}
		if periph == "" {
			continue
		}
		switch line {
		case "const(", "":
			startOfReg = true
			continue
		case ")":
			periph = ""
			continue
		}
		if startOfReg {
			startOfReg = false
			if m := regHeaderRe.FindStringSubmatch(line); m != nil {
				reg, field = m[1], ""
				continue
			}
		}
		m := constRe.FindStringSubmatch(line)
		if m == nil || reg == "" {
			continue
		}
		name := m[1]
		v, _ := strconv.ParseUint(m[2], 0, 64)
		c := constant{name: name, peripheral: periph, register: reg, value: v}
		switch {
		case strings.HasSuffix(name, "_Pos"):
			field = strings.TrimSuffix(name, "_Pos")
			c.kind, c.field = "pos", field
		case field != "" && name == field+"_Msk":
			fieldMask = v
			c.kind, c.field = "msk", field
		case field != "" && name == field:
			c.kind, c.field = "bit", field
		case field != "" && strings.HasPrefix(name, field+"_"):
			c.kind, c.field = "enum", field
		default:
			continue
		}
		c.mask = fieldMask
		out = append(out, c)
	}
	return out, sc.Err()
}

func nodeString(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	if err := format.Node(&b, fset, n); err != nil {
		return ""
	}
	return b.String()
}
