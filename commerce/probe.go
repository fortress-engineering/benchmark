// Offline temporary instrumentation only. Never part of a treatment export.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	root := os.Args[1]
	counts := map[string]map[string]int{}
	check(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		name, err := filepath.Rel(root, path)
		check(err)
		name = filepath.ToSlash(name)
		src, err := os.ReadFile(path)
		check(err)
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, name, src, 0)
		check(err)
		stats := map[string]int{"bytes": len(src)}
		counts[name] = stats
		type point struct {
			off   int
			label string
		}
		points := []point{}
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncDecl:
				stats["functions"]++
				if n.Body != nil && !strings.HasPrefix(name, "wire/") {
					points = append(points, point{files.Position(n.Body.Lbrace).Offset + 1, fmt.Sprintf("%s:%d:%s", name, files.Position(n.Pos()).Line, n.Name)})
				}
			case *ast.FuncLit:
				if !strings.HasPrefix(name, "wire/") {
					points = append(points, point{files.Position(n.Body.Lbrace).Offset + 1, fmt.Sprintf("%s:%d:closure", name, files.Position(n.Pos()).Line)})
				}
			case *ast.TypeSpec:
				stats["types"]++
			case *ast.BlockStmt, *ast.EmptyStmt:
			case ast.Stmt:
				stats["statements"]++
			}
			return true
		})
		for i := len(points) - 1; i >= 0; i-- {
			p := points[i]
			insert := []byte(fmt.Sprintf("println(%q);", p.label))
			src = append(src[:p.off], append(insert, src[p.off:]...)...)
		}
		check(os.WriteFile(path, src, 0600))
		return nil
	}))
	check(json.NewEncoder(os.Stdout).Encode(counts))
}
