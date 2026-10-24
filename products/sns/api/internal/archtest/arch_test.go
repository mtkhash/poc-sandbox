// Package archtest は、依存の向きの決まりを検査する（day35）。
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

func TestCoreDoesNotKnowTheOutside(t *testing.T) {
	for path, ims := range imports(t, "../core") {
		for _, im := range ims {
			switch {
			case strings.HasPrefix(im, module+"/internal/adapter"):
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

func TestAdaptersDoNotKnowEachOther(t *testing.T) {
	for path, ims := range imports(t, "../adapter") {
		self := filepath.Dir(strings.TrimPrefix(path, "../"))
		for _, im := range ims {
			if strings.HasPrefix(im, module+"/internal/adapter/") && !strings.HasSuffix(self, strings.TrimPrefix(im, module+"/internal/")) {
				t.Errorf("%s: adapter が別の adapter を import している: %s", path, im)
			}
		}
	}
}

func TestOnlyHTTPAdapterKnowsGeneratedTypes(t *testing.T) {
	for path, ims := range imports(t, "../adapter") {
		if strings.Contains(path, "/httpapi/") {
			continue
		}
		for _, im := range ims {
			// claude は仕様の JSON Schema を受け取るだけで、oapi の型は使わない
			if im == module+"/oapi" {
				t.Errorf("%s: httpapi 以外が oapi を import している", path)
			}
		}
	}
}

func TestNobodyImportsMain(t *testing.T) {
	for _, dir := range []string{"../core", "../adapter", "../fake"} {
		for path, ims := range imports(t, dir) {
			if slices.Contains(ims, module) {
				t.Errorf("%s: package main は import できない", path)
			}
		}
	}
}
