// 小さな HTTP サーバー。strace で1リクエストのシステムコールを見る（day45 ステップ1）
package main

import (
	"io"
	"log"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello\n"))
	})
	// ファイルを開いて返す。fd の表にファイルが並ぶのを見る（day45 ステップ2）
	http.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		f, err := os.Open("data.txt")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer f.Close()
		io.Copy(w, f)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
