// Read a manifest of selected Go files from stdin. Never load or execute project code.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Function struct {
	Line       int
	Name       string
	Complexity int
}
type File struct {
	Package            string
	Imports            []string
	Functions          []Function
	Documented, Public int
}

func score(body *ast.BlockStmt) int {
	count := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			count++
		case *ast.CaseClause:
			if v.List != nil {
				count++
			}
		case *ast.CommClause:
			if v.Comm != nil {
				count++
			}
		case *ast.BinaryExpr:
			if v.Op == token.LAND || v.Op == token.LOR {
				count++
			}
		}
		return true
	})
	return count
}

func parse(path string) (File, error) {
	fs := token.NewFileSet()
	node, err := parser.ParseFile(fs, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return File{}, err
	}
	result := File{Package: node.Name.Name, Imports: []string{}, Functions: []Function{}}
	for _, spec := range node.Imports {
		dep, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return File{}, err
		}
		result.Imports = append(result.Imports, dep)
	}
	ast.Inspect(node, func(n ast.Node) bool {
		var name string
		var body *ast.BlockStmt
		switch fn := n.(type) {
		case *ast.FuncDecl:
			body = fn.Body
			name = fn.Name.Name
			if fn.Name.IsExported() {
				result.Public++
				if fn.Doc != nil && strings.TrimSpace(fn.Doc.Text()) != "" {
					result.Documented++
				}
			}
		case *ast.FuncLit:
			name = "<literal>"
			body = fn.Body
		}
		if body != nil {
			result.Functions = append(result.Functions, Function{fs.PositionFor(n.Pos(), false).Line, name, score(body)})
		}
		return true
	})
	return result, nil
}

func main() {
	var files []string
	if err := json.NewDecoder(os.Stdin).Decode(&files); err != nil {
		log.Fatal(err)
	}
	results := map[string]File{}
	for _, path := range files {
		if !filepath.IsLocal(path) || filepath.Ext(path) != ".go" {
			log.Fatal(fmt.Errorf("invalid manifest path %q", path))
		}
		info, err := parse(path)
		if err != nil {
			log.Fatal(err)
		}
		results[path] = info
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		log.Fatal(err)
	}
}
