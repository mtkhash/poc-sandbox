// 小さな HTTP サーバー。strace で1リクエストのシステムコールを見る（day45 ステップ1）
package main

import (
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello\n"))
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
