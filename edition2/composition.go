// Parse only. A logical statement is an AST statement excluding blocks and empty statements.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
)

type counts struct {
	Statements, Declarations, CommentBytes, Executable, Logical int
}

func main() {
	var paths []string
	if json.NewDecoder(os.Stdin).Decode(&paths) != nil {
		panic("manifest")
	}
	results := map[string]counts{}
	for _, path := range paths {
		if !filepath.IsLocal(path) || filepath.Ext(path) != ".go" {
			panic("path")
		}
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, path, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			panic(err)
		}
		var c counts
		for _, group := range file.Comments {
			for _, comment := range group.List {
				c.CommentBytes += len(comment.Text)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.EmptyStmt, *ast.BlockStmt:
			case ast.Decl:
				c.Declarations++
			case *ast.DeclStmt, *ast.LabeledStmt, *ast.CaseClause, *ast.CommClause:
				c.Statements++
			case ast.Stmt:
				c.Statements++
				c.Executable++
			}
			return true
		})
		c.Logical = c.Declarations + c.Statements
		results[path] = c
	}
	if json.NewEncoder(os.Stdout).Encode(results) != nil {
		panic("encode")
	}
}
