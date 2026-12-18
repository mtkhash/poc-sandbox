// Package archtest は、依存の向きの決まりを検査する（day35。day36 でモジュールの規則を足した）。
// モジュール（account・social）の中身は <module>/internal の下にあり、別のモジュールと package main からの import は、コンパイラが止める。
// コンパイラが止めないのは、(1) モジュールの口（internal/account・internal/social）を別のモジュールが import すること、
// (2) モジュールの中での向き（core → adapter）。この2つをここで検査する。
// Go のコンパイラは「core は外側を import してはいけない」を知らない。internal/adapter/pg が core の型を使うので、
// core が pg を import すると循環でビルドが落ちるが、それはたまたまで、pg が core を使わない作りなら通ってしまう。
// C# なら csproj の参照（Domain は Infrastructure を参照できない）が強制するところを、ここでは import を読むテストで受け持つ
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const module = "sns-api"

// imports は、dir の下の（テストを除く）Go ファイルごとに、import しているパスを返す
func imports(t *testing.T, dir string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, im := range f.Imports {
			out[path] = append(out[path], strings.Trim(im.Path.Value, `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// 外の相手に触るための標準ライブラリ。core はこれらを使わない（外の相手は口を通す）
var infraStd = []string{"net/http", "database/sql", "net/smtp", "net", "os", "os/exec", "io/ioutil"}

// modules は、モジュール。dir は archtest から見た場所
var modules = []string{"account", "social"}

func coreDirs() (out []string) {
	for _, m := range modules {
		out = append(out, "../"+m+"/internal/core")
	}
	return append(out, "../shared")
}

func adapterDirs() (out []string) {
	for _, m := range modules {
		out = append(out, "../"+m+"/internal/adapter")
	}
	return out
}

func TestCoreDoesNotKnowTheOutside(t *testing.T) {
	for _, dir := range coreDirs() {
		for path, ims := range imports(t, dir) {
			for _, im := range ims {
				switch {
				case strings.Contains(im, "/internal/adapter/") || strings.HasSuffix(im, "/internal/adapter"):
					t.Errorf("%s: core が adapter を import している: %s", path, im)
				case im == module+"/oapi":
					t.Errorf("%s: core が生成した oapi を import している（oapi は httpapi で止める）: %s", path, im)
				case slices.Contains(infraStd, im):
					t.Errorf("%s: core が外の相手に触る標準ライブラリを import している: %s", path, im)
				case strings.Contains(im, ".") && !strings.HasPrefix(im, module) && im != "github.com/google/uuid":
					t.Errorf("%s: core が uuid 以外の外のライブラリを import している: %s", path, im)
				}
			}
		}
	}
}

func TestAdaptersDoNotKnowEachOther(t *testing.T) {
	for _, dir := range adapterDirs() {
		for path, ims := range imports(t, dir) {
			self := filepath.Dir(path)
			for _, im := range ims {
				// 例: sns-api/internal/account/internal/adapter/pg を、同じ module の別の adapter が import してはいけない
				if i := strings.Index(im, "/internal/adapter/"); strings.HasPrefix(im, module) && i >= 0 && !strings.HasSuffix(filepath.ToSlash(self), im[i+len("/internal"):]) {
					t.Errorf("%s: adapter が別の adapter を import している: %s", path, im)
				}
			}
		}
	}
}

func TestOnlyHTTPAdapterKnowsGeneratedTypes(t *testing.T) {
	for _, dir := range adapterDirs() {
		for path, ims := range imports(t, dir) {
			if strings.Contains(path, "/httpapi/") {
				continue
			}
			if slices.Contains(ims, module+"/oapi") {
				t.Errorf("%s: httpapi 以外が oapi を import している", path)
			}
		}
	}
}

// モジュールは、別のモジュールの口も中身も import しない。共有してよいのは internal/shared だけ（day36）。
// 中身はコンパイラが止めるが、口（internal/account など）は止めないので、ここで検査する
func TestModulesDoNotKnowEachOther(t *testing.T) {
	for _, m := range modules {
		for path, ims := range imports(t, "../"+m) {
			for _, im := range ims {
				for _, other := range modules {
					if other != m && (im == module+"/internal/"+other || strings.HasPrefix(im, module+"/internal/"+other+"/")) {
						t.Errorf("%s: モジュール %s が %s を import している: %s", path, m, other, im)
					}
				}
			}
		}
	}
}

// 中身（internal の下）は、自分のモジュールの口を import しない（口は中身を組み立てる側。向きは外 → 中）
func TestInsideDoesNotImportItsOwnFacade(t *testing.T) {
	for _, m := range modules {
		for path, ims := range imports(t, "../"+m+"/internal") {
			if slices.Contains(ims, module+"/internal/"+m) {
				t.Errorf("%s: モジュールの中身が自分の口を import している", path)
			}
		}
	}
}

// 共有（internal/shared）は、モジュールを import しない
func TestSharedDoesNotKnowModules(t *testing.T) {
	for path, ims := range imports(t, "../shared") {
		for _, im := range ims {
			for _, m := range modules {
				if im == module+"/internal/"+m || strings.HasPrefix(im, module+"/internal/"+m+"/") {
					t.Errorf("%s: shared がモジュール %s を import している: %s", path, m, im)
				}
			}
		}
	}
}

func TestNobodyImportsMain(t *testing.T) {
	for _, dir := range append(append(coreDirs(), adapterDirs()...), "../account", "../social") {
		for path, ims := range imports(t, dir) {
			if slices.Contains(ims, module) {
				t.Errorf("%s: package main は import できない", path)
			}
		}
	}
}
