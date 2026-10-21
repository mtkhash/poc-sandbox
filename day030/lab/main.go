// day30 の検証用。わざと危ない書き方を入れて、CodeQL と Semgrep が見つけるかを比べる（使い捨て）
package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"os/exec"
)

var db *sql.DB

func search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	// 1. SQL インジェクション: 入力を文字列で組み立てる
	rows, err := db.Query("SELECT body FROM posts WHERE body LIKE '%" + q + "%'")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	// 2. XSS: 入力をエスケープせずに HTML へ
	fmt.Fprintf(w, "<h1>%s の結果</h1>", q)
}

func ping(w http.ResponseWriter, r *http.Request) {
	// 3. コマンドインジェクション: 入力をシェルへ
	out, _ := exec.Command("sh", "-c", "ping -c1 "+r.URL.Query().Get("host")).Output()
	w.Write(out)
}

func main() {
	http.HandleFunc("/search", search)
	http.HandleFunc("/ping", ping)
	http.ListenAndServe(":8080", nil)
}
