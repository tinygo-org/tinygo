package fix

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const gcRootsDoc = `gcroots: group the pointer fields of a struct

Each run of adjacent pointers in a global costs one entry in
runtime.gcGlobalRoots. This analyzer reports a struct when another field order
has fewer runs and is not larger. Fields retain their order within each group.

This analyzer is off by default because only global variables use these entries.`

// newGCRoots returns the analyzer that groups the pointer fields of a struct.
func newGCRoots() *analysis.Analyzer {
	a := &analysis.Analyzer{Name: "gcroots", Doc: gcRootsDoc}
	names := a.Flags.String("types", "", "comma-separated struct types to check (default all)")
	a.Run = func(pass *analysis.Pass) (any, error) {
		var only []string
		if *names != "" {
			only = strings.Split(*names, ",")
			for _, name := range only {
				if pass.Pkg.Scope().Lookup(name) == nil {
					return nil, fmt.Errorf("no type %s in %s", name, pass.Pkg.Path())
				}
			}
		}
		for _, file := range pass.Files {
			for node := range ast.Preorder(file) {
				spec, ok := node.(*ast.TypeSpec)
				if !ok || only != nil && !slices.Contains(only, spec.Name.Name) {
					continue
				}
				if node, ok := spec.Type.(*ast.StructType); ok {
					if err := checkGCRoots(pass, spec.Name.Name, node); err != nil {
						return nil, err
					}
				}
			}
		}
		return nil, nil
	}
	return a
}

func checkGCRoots(pass *analysis.Pass, name string, node *ast.StructType) error {
	typ := pass.TypesInfo.TypeOf(node).(*types.Struct)
	if hasTypeParam(typ) {
		return nil
	}
	layout := pointerLayout{pass.TypesSizes, pass.TypesSizes.Sizeof(types.Typ[types.UnsafePointer])}

	type field struct {
		vars  []*types.Var
		text  string
		group int
	}
	tokenFile := pass.Fset.File(node.Pos())
	source, err := pass.ReadFile(tokenFile.Name())
	if err != nil {
		return err
	}
	var fields []field
	index, start := 0, tokenFile.Offset(node.Fields.Opening)+1
	for _, f := range node.Fields.List {
		end := f.End()
		if f.Comment != nil {
			end = f.Comment.End()
		}
		// The text between two fields moves with the second field.
		text := strings.TrimLeft(string(source[start:tokenFile.Offset(end)]), "; \t")
		start = tokenFile.Offset(end)
		item := field{text: text, group: layout.group(typ.Field(index).Type())}
		for range max(1, len(f.Names)) {
			item.vars = append(item.vars, typ.Field(index))
			index++
		}
		fields = append(fields, item)
	}
	slices.SortStableFunc(fields, func(a, b field) int { return a.group - b.group })

	var vars []*types.Var
	var text strings.Builder
	for _, f := range fields {
		vars = append(vars, f.vars...)
		text.WriteString("\n" + strings.TrimPrefix(f.text, "\n"))
	}
	grouped := types.NewStruct(vars, nil)
	before, after := layout.runs(typ), layout.runs(grouped)
	if after >= before || layout.sizes.Sizeof(grouped) > layout.sizes.Sizeof(typ) {
		return nil
	}
	pass.Report(analysis.Diagnostic{
		Pos:     node.Pos(),
		End:     node.End(),
		Message: fmt.Sprintf("%s has %d runs of pointers, but %d is possible", name, before, after),
		SuggestedFixes: []analysis.SuggestedFix{{
			Message: "Group the pointer fields",
			TextEdits: []analysis.TextEdit{{
				Pos:     node.Fields.Opening + 1,
				End:     tokenFile.Pos(start),
				NewText: []byte(text.String()),
			}},
		}},
	})
	return nil
}

type pointerLayout struct {
	sizes       types.Sizes
	pointerSize int64
}

// group returns the sort key of a field. A field that ends with a pointer is
// before the fields of only pointers, and a field that starts with one is after.
func (l pointerLayout) group(typ types.Type) int {
	offsets := l.offsets(nil, typ, 0)
	switch {
	case len(offsets) == 0:
		return 3
	case int64(len(offsets))*l.pointerSize == l.sizes.Sizeof(typ):
		return 1
	case offsets[0] == 0:
		return 2
	case offsets[len(offsets)-1]+l.pointerSize == l.sizes.Sizeof(typ):
		return 0
	default:
		return 3
	}
}

// runs returns the number of separate runs of pointers in typ.
func (l pointerLayout) runs(typ types.Type) int {
	runs, end := 0, int64(-1)
	for _, offset := range l.offsets(nil, typ, 0) {
		if offset != end {
			runs++
		}
		end = offset + l.pointerSize
	}
	return runs
}

// offsets appends the offset of each pointer in typ.
func (l pointerLayout) offsets(offsets []int64, typ types.Type, base int64) []int64 {
	switch typ := typ.Underlying().(type) {
	case *types.Basic:
		if typ.Kind() == types.String || typ.Kind() == types.UnsafePointer {
			return append(offsets, base)
		}
	case *types.Pointer, *types.Map, *types.Chan, *types.Slice:
		return append(offsets, base)
	case *types.Signature, *types.Interface:
		return append(offsets, base, base+l.pointerSize)
	case *types.Array:
		if len(l.offsets(nil, typ.Elem(), 0)) == 0 {
			return offsets
		}
		size := l.sizes.Sizeof(typ.Elem())
		for i := range typ.Len() {
			offsets = l.offsets(offsets, typ.Elem(), base+i*size)
		}
	case *types.Struct:
		fields := slices.Collect(typ.Fields())
		for i, offset := range l.sizes.Offsetsof(fields) {
			offsets = l.offsets(offsets, fields[i].Type(), base+offset)
		}
	}
	return offsets
}

// hasTypeParam reports whether the layout of typ depends on a type parameter.
func hasTypeParam(typ types.Type) bool {
	if _, ok := types.Unalias(typ).(*types.TypeParam); ok {
		return true
	}
	switch typ := typ.Underlying().(type) {
	case *types.Array:
		return hasTypeParam(typ.Elem())
	case *types.Struct:
		for field := range typ.Fields() {
			if hasTypeParam(field.Type()) {
				return true
			}
		}
	}
	return false
}
