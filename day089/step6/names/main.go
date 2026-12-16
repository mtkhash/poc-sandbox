// day89 ステップ6 の B: package main のファイルを2つに分けた時、境目をまたぐ名前を数える（公開する名前と、逆向きの参照）。
// api の場所で `go run <この場所>/main.go auth limits …`（移すファイル。.go は付けない）
package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	var move []string
	for _, a := range os.Args[1:] {
		move = append(move, a+".go") // .go を付けて渡すと、go run が一緒にコンパイルする物だと受け取る
	}
	fset := token.NewFileSet()
	names, _ := filepath.Glob("*.go")
	var files []*ast.File
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			panic(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	pkg, err := (&types.Config{Importer: importer.ForCompiler(fset, "source", nil)}).Check("main", fset, files, info)
	if err != nil {
		panic(err)
	}
	out, back := map[string]bool{}, map[string]bool{}
	for id, o := range info.Uses {
		if o.Pkg() != pkg {
			continue
		}
		v, isVar := o.(*types.Var)
		fn, isFn := o.(*types.Func)
		member := isVar && v.IsField() || isFn && fn.Signature().Recv() != nil
		if o.Parent() != pkg.Scope() && !member {
			continue
		}
		in := slices.Contains(move, fset.Position(id.Pos()).Filename)
		def := slices.Contains(move, fset.Position(o.Pos()).Filename)
		if def && !in {
			out[o.Name()] = true
		}
		if !def && in {
			back[o.Name()] = true
		}
	}
	fmt.Printf("公開する名前 %d: %v\n逆向きの参照 %d: %v\n", len(out), slices.Sorted(maps.Keys(out)), len(back), slices.Sorted(maps.Keys(back)))
}
