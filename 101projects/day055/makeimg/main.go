// day55 の実験で使う画像を作る（標準ライブラリだけ）。out/ に書き出す
//
//	photo.jpg  … 4000×3000 の JPEG（模様つき）
//	photo.png  … 同じ絵を 1200×900 で PNG
//	polyglot.jpg … 小さな正しい JPEG の後ろに HTML をつないだ物（ステップ2）
//	bomb-gray.png・bomb-rgba.png … 30000×30000 の真っ黒な PNG（デコード爆弾。ステップ3）
//	exif.jpg  … 4000×3000 の JPEG に、GPS（東京駅あたり）と Orientation = 6（表示の時に右へ 90° 回す）の EXIF を入れた物（ステップ4）
//	exif.png  … 1200×900 の PNG に、同じ EXIF を eXIf の区画で入れた物
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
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

	b.Reset()
	jpeg.Encode(&b, picture(4000, 3000), &jpeg.Options{Quality: 90})
	t := tiff()
	app1 := append([]byte("Exif\x00\x00"), t...)
	seg := []byte{0xFF, 0xE1, byte((len(app1) + 2) >> 8), byte(len(app1) + 2)}
	j := b.Bytes()
	write("exif.jpg", append(append(append([]byte{}, j[:2]...), append(seg, app1...)...), j[2:]...)) // SOI の直後に APP1

	b.Reset()
	png.Encode(&b, picture(1200, 900))
	write("exif.png", withPNGChunk(b.Bytes(), "eXIf", t))

	if len(os.Args) > 1 && os.Args[1] == "exif" {
		return
	}
	bomb("bomb-gray.png", 30000, 30000, false)
	bomb("bomb-rgba.png", 30000, 30000, true)
}

// bomb は、w×h の真っ黒な PNG を、絵をメモリに持たずに書く（行ごとに zlib に流す）。展開すると w×h×bpp バイト（ステップ3）
func bomb(name string, w, h int, rgba bool) {
	f, err := os.Create(filepath.Join("out", name))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	chunk := func(typ string, data []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(data)))
		f.Write(n[:])
		c := crc32.NewIEEE()
		c.Write([]byte(typ))
		c.Write(data)
		f.Write([]byte(typ))
		f.Write(data)
		binary.BigEndian.PutUint32(n[:], c.Sum32())
		f.Write(n[:])
	}
	f.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = 8, 0 // 8 ビット、灰色
	bpp := 1
	if rgba {
		ihdr[9], bpp = 6, 4
	}
	chunk("IHDR", ihdr)
	var idat bytes.Buffer
	z, _ := zlib.NewWriterLevel(&idat, zlib.BestCompression)
	row := make([]byte, 1+w*bpp) // 先頭はフィルターの種類（0 = なし）
	for range h {
		z.Write(row)
	}
	z.Close()
	chunk("IDAT", idat.Bytes())
	chunk("IEND", nil)
}

// tiff は、EXIF の中身（TIFF の形、ビッグエンディアン）。IFD0 に Orientation = 6 と GPS の IFD への位置、GPS の IFD に緯度経度
func tiff() []byte {
	be := binary.BigEndian
	var t bytes.Buffer
	t.Write([]byte("MM\x00\x2a\x00\x00\x00\x08"))
	entry := func(tag, typ uint16, count, value uint32) {
		var e [12]byte
		be.PutUint16(e[0:], tag)
		be.PutUint16(e[2:], typ)
		be.PutUint32(e[4:], count)
		be.PutUint32(e[8:], value)
		t.Write(e[:])
	}
	// IFD0（8 から）: 2つの項目 = 2 + 2×12 + 4 = 30 バイト → GPS の IFD は 38 から
	t.Write([]byte{0, 2})
	entry(0x0112, 3, 1, 6<<16) // Orientation（SHORT は値を左に詰める）
	entry(0x8825, 4, 1, 38)    // GPSInfo の位置
	t.Write([]byte{0, 0, 0, 0})
	// GPS の IFD（38 から）: 4つ = 2 + 48 + 4 = 54 → 有理数は 92 から（緯度 24 バイト・経度 24 バイト）
	t.Write([]byte{0, 4})
	entry(1, 2, 2, uint32('N')<<24)
	entry(2, 5, 3, 92)
	entry(3, 2, 2, uint32('E')<<24)
	entry(4, 5, 3, 116)
	t.Write([]byte{0, 0, 0, 0})
	rat := func(n, d uint32) { binary.Write(&t, be, [2]uint32{n, d}) }
	rat(35, 1)
	rat(40, 1)
	rat(4872, 100) // 35°40'48.72"N
	rat(139, 1)
	rat(46, 1)
	rat(1032, 100) // 139°46'10.32"E
	return t.Bytes()
}

// withPNGChunk は、IHDR の直後に区画を1つ差し込む
func withPNGChunk(p []byte, typ string, data []byte) []byte {
	var c bytes.Buffer
	binary.Write(&c, binary.BigEndian, uint32(len(data)))
	c.WriteString(typ)
	c.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(data)
	binary.Write(&c, binary.BigEndian, crc.Sum32())
	at := 8 + 8 + 13 + 4 // シグネチャ + IHDR（長さ・種類・13 バイト・CRC）
	return append(append(append([]byte{}, p[:at]...), c.Bytes()...), p[at:]...)
}
