// ステップ5: 同じぼかしをサーバー（Go のネイティブ）でする。web/ も配るので、ページと同じオリジンになる
//
//	POST /blur?r=10           JPEG を受け取り、ぼかした JPEG（品質 90）を返す
//	POST /blur-raw?w=&h=&r=10 RGBA の画素をそのまま受け取り、そのまま返す
//
// 各段の時間は Server-Timing ヘッダーで返す
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"time"
)

func blurLine(src, dst []byte, start, step, n, r int) {
	div := uint32(2*r + 1)
	at := func(i int) int { return start + min(max(i, 0), n-1)*step }
	for c := range 4 {
		var sum uint32
		for k := -r; k <= r; k++ {
			sum += uint32(src[at(k)+c])
		}
		for i := range n {
			dst[start+i*step+c] = byte((sum + div/2) / div)
			sum += uint32(src[at(i+r+1)+c])
			sum -= uint32(src[at(i-r)+c])
		}
	}
}

// blur は img/go/main.go と同じ計算
func blur(px []byte, w, h, r int) {
	tmp := make([]byte, len(px))
	for y := range h {
		blurLine(px, tmp, y*w*4, 4, w, r)
	}
	for x := range w {
		blurLine(tmp, px, x*4, w*4, h, r)
	}
}

type timing struct {
	buf  bytes.Buffer
	last time.Time
}

func (t *timing) mark(name string) {
	now := time.Now()
	if t.buf.Len() > 0 {
		t.buf.WriteString(", ")
	}
	fmt.Fprintf(&t.buf, "%s;dur=%.1f", name, float64(now.Sub(t.last).Microseconds())/1000)
	t.last = now
}

func intParam(r *http.Request, name string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil {
		return v
	}
	return def
}

func main() {
	http.HandleFunc("POST /blur", func(w http.ResponseWriter, r *http.Request) {
		t := &timing{last: time.Now()}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		t.mark("read")
		src, err := jpeg.Decode(bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		t.mark("decode")
		b := src.Bounds()
		rgba := image.NewRGBA(b)
		draw.Draw(rgba, b, src, b.Min, draw.Src) // YCbCr → RGBA
		t.mark("rgba")
		blur(rgba.Pix, b.Dx(), b.Dy(), intParam(r, "r", 10))
		t.mark("blur")
		var out bytes.Buffer
		if err := jpeg.Encode(&out, rgba, &jpeg.Options{Quality: 90}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		t.mark("encode")
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Server-Timing", t.buf.String())
		w.Write(out.Bytes())
	})
	http.HandleFunc("POST /blur-raw", func(w http.ResponseWriter, r *http.Request) {
		t := &timing{last: time.Now()}
		px, err := io.ReadAll(r.Body)
		width, height := intParam(r, "w", 0), intParam(r, "h", 0)
		if err != nil || len(px) != width*height*4 {
			http.Error(w, "w×h×4 バイトの RGBA を送る", http.StatusBadRequest)
			return
		}
		t.mark("read")
		blur(px, width, height, intParam(r, "r", 10))
		t.mark("blur")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Server-Timing", t.buf.String())
		w.Write(px)
	})
	mime.AddExtensionType(".wasm", "application/wasm") // 登録しないと text/plain で返り、instantiateStreaming が失敗する
	http.Handle("/", http.FileServer(http.Dir("."))) // 実行した場所（day041/）を配る
	log.Println("http://localhost:8042/web/")
	log.Fatal(http.ListenAndServe(":8042", nil))
}
