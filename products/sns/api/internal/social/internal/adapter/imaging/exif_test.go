package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

// tiff6 は、IFD0 に Orientation = 6 だけを持つ TIFF（ビッグエンディアン）
func tiff6() []byte {
	var t bytes.Buffer
	t.WriteString("MM\x00\x2a\x00\x00\x00\x08\x00\x01")
	binary.Write(&t, binary.BigEndian, []uint16{0x0112, 3, 0, 1, 6, 0})
	t.Write([]byte{0, 0, 0, 0})
	return t.Bytes()
}

func TestOrientationJPEG(t *testing.T) {
	app1 := append([]byte("Exif\x00\x00"), tiff6()...)
	d := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, byte((len(app1) + 2) >> 8), byte(len(app1) + 2)}, app1...)
	d = append(d, 0xFF, 0xDA, 0, 2)
	if o := orientation(d, "image/jpeg"); o != 6 {
		t.Fatal(o)
	}
	if o := orientation(d[:20], "image/jpeg"); o != 1 { // 途中で切れた物は読まずに 1
		t.Fatal(o)
	}
}

// 右へ 90° 回すと、左上の画素が右上に来て、縦と横が入れ替わる
func TestOrient6(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.Set(0, 0, color.RGBA{255, 0, 0, 255})
	dst := orient(src, 6)
	if b := dst.Bounds(); b.Dx() != 2 || b.Dy() != 3 {
		t.Fatal(b)
	}
	if c := dst.RGBAAt(1, 0); c.R != 255 {
		t.Fatal(c)
	}
}

// 信頼できないバイト列で、範囲の外を読んで panic しないか
func FuzzOrientation(f *testing.F) {
	app1 := append([]byte("Exif\x00\x00"), tiff6()...)
	f.Add(append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(app1) + 2)}, app1...), "image/jpeg")
	f.Add(append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x12eXIf"), tiff6()...), "image/png")
	f.Add(append([]byte("RIFF\x00\x00\x00\x00WEBPEXIF\x12\x00\x00\x00"), tiff6()...), "image/webp")
	f.Fuzz(func(t *testing.T, d []byte, ct string) {
		if o := orientation(d, ct); o < 1 || o > 8 {
			t.Fatal(o)
		}
	})
}
