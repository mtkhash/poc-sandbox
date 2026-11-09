package imaging

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"sns-api/internal/social/internal/core/media"

	"golang.org/x/image/draw"
)

// photo は、4000×3000 の JPEG（day055/makeimg と同じ形の模様）
func photo(tb testing.TB, w, h int) []byte {
	tb.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x ^ y) & 0xff), 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		tb.Fatal(err)
	}
	return b.Bytes()
}

func TestTooManyPixels(t *testing.T) {
	_, err := Processor{MaxPixels: 100 * 100}.Process(context.Background(), photo(t, 200, 100), "image/jpeg", media.Sizes)
	if !errors.Is(err, media.ErrTooManyPixels) {
		t.Fatal(err)
	}
}

func TestProcessDropsTrailer(t *testing.T) {
	data := append(photo(t, 64, 48), []byte("<html><script>x</script>")...)
	out, err := Processor{}.Process(context.Background(), data, "image/jpeg", media.Sizes)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out[0].Data, []byte("<script>")) {
		t.Fatal("後ろにつないだ物が残った")
	}
}

// 縮め方ごとの速さ（day55 ステップ3）。4000×3000 を長い辺 2048 と 400 に
func BenchmarkScale(b *testing.B) {
	src, err := jpeg.Decode(bytes.NewReader(photo(b, 4000, 3000)))
	if err != nil {
		b.Fatal(err)
	}
	for _, k := range []struct {
		name string
		s    draw.Scaler
	}{{"NearestNeighbor", draw.NearestNeighbor}, {"ApproxBiLinear", draw.ApproxBiLinear}, {"BiLinear", draw.BiLinear}, {"CatmullRom", draw.CatmullRom}} {
		b.Run(k.name, func(b *testing.B) {
			for b.Loop() {
				for _, e := range []int{2048, 400} {
					dst := image.NewRGBA(image.Rect(0, 0, e, e*3/4))
					k.s.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
				}
			}
		})
	}
}

// 段にする: 表示用は ApproxBiLinear で、サムネイルは表示用から CatmullRom で（採った形）
func BenchmarkScaleStaged(b *testing.B) {
	src, err := jpeg.Decode(bytes.NewReader(photo(b, 4000, 3000)))
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		display := image.NewRGBA(image.Rect(0, 0, 2048, 1536))
		draw.ApproxBiLinear.Scale(display, display.Bounds(), src, src.Bounds(), draw.Src, nil)
		thumb := image.NewRGBA(image.Rect(0, 0, 400, 300))
		draw.CatmullRom.Scale(thumb, thumb.Bounds(), display, display.Bounds(), draw.Src, nil)
	}
}

func BenchmarkProcess(b *testing.B) {
	data := photo(b, 4000, 3000)
	for b.Loop() {
		if _, err := (Processor{}).Process(context.Background(), data, "image/jpeg", media.Sizes); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	data := photo(b, 4000, 3000)
	for b.Loop() {
		if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}
