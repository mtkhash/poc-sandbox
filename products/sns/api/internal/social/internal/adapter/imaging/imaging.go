// Package imaging は、置かれた画像を展開して縮め、書き直す（day55 ステップ3）。media.Processor を満たす。
// 書き直した物には、元のファイルのピクセル以外（後ろにつないだ HTML・EXIF など）が残らない
package imaging

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"runtime"
	"time"

	"sns-api/internal/social/internal/core/media"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

type Processor struct {
	MaxPixels int64 // 展開する前に、寸法から画素の数を縛る。0 なら縛らない（実験用。ステップ3）
}

func decoder(ct string) (decode func(io.Reader) (image.Image, error), config func(io.Reader) (image.Config, error)) {
	switch ct {
	case "image/jpeg":
		return jpeg.Decode, jpeg.DecodeConfig
	case "image/png":
		return png.Decode, png.DecodeConfig
	case "image/webp":
		return webp.Decode, webp.DecodeConfig
	}
	return nil, nil
}

// Process は、ct（マジックバイトで決めた種類）の決まった展開の道具だけを使う（image.Decode の自動の判定に任せない）
func (p Processor) Process(ctx context.Context, data []byte, ct string, sizes []media.Size) ([]media.Rendition, error) {
	decode, config := decoder(ct)
	if decode == nil {
		return nil, media.ErrNotImage
	}
	// 寸法だけ先に読む（PNG なら IHDR まで）。展開した大きさは画素の数で決まり、ファイルの大きさでは縛れない
	cfg, err := config(bytes.NewReader(data))
	if err != nil {
		return nil, media.ErrNotImage
	}
	if p.MaxPixels > 0 && int64(cfg.Width)*int64(cfg.Height) > p.MaxPixels {
		return nil, media.ErrTooManyPixels
	}
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	t0 := time.Now()
	src, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, media.ErrNotImage
	}
	tDecode := time.Since(t0)
	o := orientation(data, ct) // 書き直すと EXIF は落ちるので、向きだけ先に読む（ステップ4）
	var tOrient time.Duration

	out := make([]media.Rendition, 0, len(sizes))
	t1 := time.Now()
	// 大きい順に並んだ sizes を、1つ前に縮めた物から縮める（段にする）。最初だけ元から ApproxBiLinear で、後は CatmullRom。
	// CatmullRom を元から使うと、作業場所が「縮めた幅 × 元の高さ × 32 バイト」になり、4000×3000 → 2048 で 196MB・600ms だった（ステップ3）
	from := src
	for i, s := range sizes {
		k := draw.Interpolator(draw.CatmullRom)
		if i == 0 {
			k = draw.ApproxBiLinear
		}
		dst := scale(from, s.LongEdge, k)
		if i == 0 {
			// 回すのは最初に縮めた物（表示用）。後の物はそこから縮めるので、回した向きを引き継ぐ
			t := time.Now()
			dst = orient(dst, o)
			tOrient = time.Since(t)
		}
		from = dst
		var b bytes.Buffer
		r := media.Rendition{Name: s.Name, Width: dst.Bounds().Dx(), Height: dst.Bounds().Dy()}
		// PNG は透明を残すため PNG に、ほかは JPEG に書き直す（Go には WebP を書く道具がない）
		if ct == "image/png" {
			err, r.ContentType = png.Encode(&b, dst), "image/png"
		} else {
			err, r.ContentType = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 85}), "image/jpeg"
		}
		if err != nil {
			return nil, err
		}
		r.Data = b.Bytes()
		out = append(out, r)
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// 測る（ステップ3）。展開と、縮めて書き出すまでの時間・確保した量
	slog.InfoContext(ctx, "image processed", "w", cfg.Width, "h", cfg.Height, "type", ct,
		"orientation", o, "orientMs", tOrient.Milliseconds(), "decodeMs", tDecode.Milliseconds(), "resizeEncodeMs", time.Since(t1).Milliseconds(), "allocMiB", (after.TotalAlloc-before.TotalAlloc)>>20)
	return out, nil
}

// scale は、長い辺を longEdge 以下に縮める（小さければそのまま描き写す）
func scale(src image.Image, longEdge int, k draw.Interpolator) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if m := max(w, h); m > longEdge {
		w, h = max(1, w*longEdge/m), max(1, h*longEdge/m)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	k.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}
