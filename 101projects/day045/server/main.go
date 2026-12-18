// 小さな HTTP サーバー。strace で1リクエストのシステムコールを見る（day45 ステップ1）
package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"syscall"
	"time"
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
	// Close を忘れる。fd が漏れるのを見る（day45 ステップ4）
	http.HandleFunc("/leak", func(w http.ResponseWriter, r *http.Request) {
		f, err := os.Open("data.txt")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		io.Copy(w, f)
	})
	// goroutine だけが寝る（day45 ステップ3）
	http.HandleFunc("/sleep", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Second)
		w.Write([]byte("slept\n"))
	})
	// スレッドごとカーネルで止まる（day45 ステップ3）
	http.HandleFunc("/block", func(w http.ResponseWriter, r *http.Request) {
		ts := syscall.Timespec{Sec: 1}
		syscall.Nanosleep(&ts, nil)
		w.Write([]byte("blocked\n"))
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
