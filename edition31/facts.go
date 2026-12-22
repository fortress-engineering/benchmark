// Inspect only the supplied production sources. Do not import a competitor module.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type Facts struct {
	Types, Interfaces, Globals, Operations []string
	StateFields                            int
	Generated                              bool
}

func main() {
	var names []string
	if err := json.NewDecoder(os.Stdin).Decode(&names); err != nil {
		panic(err)
	}
	output := map[string]Facts{}
	for _, name := range names {
		if !filepath.IsLocal(name) || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			panic(name)
		}
		fs := token.NewFileSet()
		source, err := parser.ParseFile(fs, name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			panic(err)
		}
		facts := Facts{Generated: ast.IsGenerated(source)}
		ast.Inspect(source, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				facts.Types = append(facts.Types, x.Name.Name)
				switch body := x.Type.(type) {
				case *ast.InterfaceType:
					facts.Interfaces = append(facts.Interfaces, x.Name.Name)
				case *ast.StructType:
					for _, f := range body.Fields.List {
						facts.StateFields += max(1, len(f.Names))
					}
				}
			case *ast.CaseClause:
				for _, expr := range x.List {
					if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						facts.Operations = append(facts.Operations, strings.Trim(lit.Value, "\""))
					}
				}
			}
			return true
		})
		for _, decl := range source.Decls {
			if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.VAR {
				for _, spec := range group.Specs {
					for _, id := range spec.(*ast.ValueSpec).Names {
						facts.Globals = append(facts.Globals, id.Name)
					}
				}
			}
		}
		output[name] = facts
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		panic(err)
	}
}
