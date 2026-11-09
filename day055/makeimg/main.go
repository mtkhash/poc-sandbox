// day55 の実験で使う画像を作る（標準ライブラリだけ）。out/ に書き出す
//
//	photo.jpg  … 4000×3000 の JPEG（模様つき）
//	photo.png  … 同じ絵を 1200×900 で PNG
//	polyglot.jpg … 小さな正しい JPEG の後ろに HTML をつないだ物（ステップ2）
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func picture(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := math.Sin(float64(x)/37) * math.Cos(float64(y)/23)
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8(128 + 127*v), 255})
		}
	}
	return img
}

func write(name string, b []byte) {
	if err := os.WriteFile(filepath.Join("out", name), b, 0o644); err != nil {
		panic(err)
	}
}

func main() {
	os.MkdirAll("out", 0o755)
	var b bytes.Buffer
	jpeg.Encode(&b, picture(4000, 3000), &jpeg.Options{Quality: 90})
	write("photo.jpg", b.Bytes())

	b.Reset()
	png.Encode(&b, picture(1200, 900))
	write("photo.png", b.Bytes())

	b.Reset()
	jpeg.Encode(&b, picture(64, 48), nil)
	b.WriteString("<html><script>alert(document.domain)</script></html>")
	write("polyglot.jpg", b.Bytes())
}
