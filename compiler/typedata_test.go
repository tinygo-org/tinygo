package compiler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadsTypeData checks that each function in internal/reflectlite that
// converts a pointer to a type descriptor has //go:attribute reads-type-data
// or compares-type-data.
// Interface lowering removes the descriptor fields if it finds no such function.
func TestReadsTypeData(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob("../src/internal/reflectlite/*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}

	// A descriptor is a struct that embeds RawType or another descriptor.
	descriptors := make(map[string]bool)
	for changed := true; changed; {
		changed = false
		for _, file := range files {
			ast.Inspect(file, func(n ast.Node) bool {
				spec, ok := n.(*ast.TypeSpec)
				if !ok || descriptors[spec.Name.Name] {
					return true
				}
				structType, ok := spec.Type.(*ast.StructType)
				if !ok {
					return true
				}
				for _, field := range structType.Fields.List {
					id, ok := field.Type.(*ast.Ident)
					if ok && len(field.Names) == 0 && (id.Name == "RawType" || descriptors[id.Name]) {
						descriptors[spec.Name.Name] = true
						changed = true
					}
				}
				return true
			})
		}
	}

	found := 0
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			reads := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if star, ok := ast.Unparen(call.Fun).(*ast.StarExpr); ok {
						if id, ok := star.X.(*ast.Ident); ok && descriptors[id.Name] {
							reads = true
						}
					}
				}
				return true
			})
			if !reads {
				continue
			}
			found++
			marked := false
			if fn.Doc != nil {
				for _, comment := range fn.Doc.List {
					switch comment.Text {
					case "//go:attribute reads-type-data", "//go:attribute compares-type-data":
						marked = true
					}
				}
			}
			if !marked {
				t.Errorf("%s: %s reads a type descriptor without //go:attribute reads-type-data or compares-type-data", fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
	}
	if found == 0 {
		t.Error("found no function that reads a type descriptor")
	}
}
