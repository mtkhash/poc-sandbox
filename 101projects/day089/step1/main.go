// core の Service のメソッドを、決まりの重さで数える（day89 ステップ1）。
// 薄い = 本文が return 1文だけで、その中身が口（s.X.Y(...)）の呼び出し1つ。
// 分岐 = if・for・case・&&・|| の数（if err != nil だけの if は数えない）
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type row struct {
	methods, thin, branches, ifaces, ifaceMethods, lines int
	names                                                []string
}

func isPortCall(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr) // s.X.Y
	if !ok {
		return false
	}
	in, ok := sel.X.(*ast.SelectorExpr) // s.X
	if !ok {
		return false
	}
	_, ok = in.X.(*ast.Ident)
	return ok
}

func errOnly(e ast.Expr) bool {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.NEQ {
		return false
	}
	x, ok1 := b.X.(*ast.Ident)
	y, ok2 := b.Y.(*ast.Ident)
	return ok1 && ok2 && x.Name == "err" && y.Name == "nil"
}

func main() {
	rows := map[string]*row{}
	for _, root := range os.Args[1:] {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			r := rows[f.Name.Name]
			if r == nil {
				r = &row{}
				rows[f.Name.Name] = r
			}
			r.lines += fset.File(f.Pos()).LineCount()
			for _, decl := range f.Decls {
				if g, ok := decl.(*ast.GenDecl); ok {
					for _, s := range g.Specs {
						if ts, ok := s.(*ast.TypeSpec); ok {
							if it, ok := ts.Type.(*ast.InterfaceType); ok {
								r.ifaces++
								r.ifaceMethods += len(it.Methods.List)
							}
						}
					}
				}
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.IfStmt:
						if !errOnly(n.Cond) {
							r.branches++
						}
					case *ast.ForStmt, *ast.RangeStmt:
						r.branches++
					case *ast.CaseClause:
						if n.List != nil {
							r.branches++
						}
					case *ast.BinaryExpr:
						if n.Op == token.LAND || n.Op == token.LOR {
							r.branches++
						}
					}
					return true
				})
				if fn.Recv == nil || !fn.Name.IsExported() {
					continue
				}
				st, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				id, ok := st.X.(*ast.Ident)
				if !ok || id.Name != "Service" {
					continue
				}
				r.methods++
				if len(fn.Body.List) == 1 {
					if ret, ok := fn.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 && isPortCall(ret.Results[0]) {
						r.thin++
						r.names = append(r.names, fn.Name.Name)
					}
				}
			}
			return nil
		})
		if err != nil {
			panic(err)
		}
	}
	keys := []string{}
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return rows[keys[i]].branches > rows[keys[j]].branches })
	var t row
	fmt.Println("| 機能 | 行 | メソッド | 薄い | 分岐 | 口 | 口のメソッド | 薄いメソッド |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, k := range keys {
		r := rows[k]
		fmt.Printf("| %s | %d | %d | %d | %d | %d | %d | %s |\n", k, r.lines, r.methods, r.thin, r.branches, r.ifaces, r.ifaceMethods, strings.Join(r.names, "・"))
		t.lines += r.lines
		t.methods += r.methods
		t.thin += r.thin
		t.branches += r.branches
		t.ifaces += r.ifaces
		t.ifaceMethods += r.ifaceMethods
	}
	fmt.Printf("| 計 | %d | %d | %d (%.0f%%) | %d | %d | %d | |\n", t.lines, t.methods, t.thin, 100*float64(t.thin)/float64(t.methods), t.branches, t.ifaces, t.ifaceMethods)
}
