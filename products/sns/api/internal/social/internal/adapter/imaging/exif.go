package imaging

// EXIF の向き（Orientation）だけを読む（day55 ステップ4）。書き直すと EXIF はすべて落ちる（位置情報も消える）ので、
// 向きだけは先に読んでピクセルに焼き込む。読むのは信頼できないバイト列なので、範囲の外を読まないように1つずつ確かめる

import (
	"bytes"
	"encoding/binary"
	"image"
)

// orientation は、EXIF の向き（1〜8）。なければ・読めなければ 1（そのまま）
func orientation(data []byte, ct string) int {
	var t []byte
	switch ct {
	case "image/jpeg":
		t = jpegEXIF(data)
	case "image/png":
		t = chunkEXIF(data, 8, binary.BigEndian, "eXIf", "IDAT", 4, false)
	case "image/webp":
		t = bytes.TrimPrefix(chunkEXIF(data, 12, binary.LittleEndian, "EXIF", "", 0, true), []byte("Exif\x00\x00"))
	}
	if o := tiffOrientation(t); o >= 1 && o <= 8 {
		return o
	}
	return 1
}

// jpegEXIF は、APP1（FF E1）の "Exif\0\0" の後ろ。画像の本体（SOS、FF DA）の前までを探す
func jpegEXIF(d []byte) []byte {
	for i := 2; i+4 <= len(d) && d[i] == 0xFF; {
		marker, n := d[i+1], int(binary.BigEndian.Uint16(d[i+2:]))
		if marker == 0xDA || n < 2 || i+2+n > len(d) {
			return nil
		}
		if seg := d[i+4 : i+2+n]; marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return seg[6:]
		}
		i += 2 + n
	}
	return nil
}

// chunkEXIF は、区画（長さ・種類・中身・CRC の並び）から typ を探す。PNG は長さが BigEndian で CRC あり、WebP（RIFF）は LittleEndian で偶数に詰める
func chunkEXIF(d []byte, start int, bo binary.ByteOrder, typ, stop string, crc int, padOdd bool) []byte {
	for i := start; i+8 <= len(d); {
		n, name := int(bo.Uint32(d[i:])), string(d[i+4:i+8])
		if n < 0 || n > len(d)-i-8 || name == stop {
			return nil
		}
		if name == typ {
			return d[i+8 : i+8+n]
		}
		i += 8 + n + crc
		if padOdd && n%2 == 1 { // RIFF は奇数の長さの後に1バイト詰める
			i++
		}
	}
	return nil
}

// tiffOrientation は、TIFF の形（"II"・"MM" で始まる）の IFD0 から 0x0112 を探す
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	off := int(bo.Uint32(t[4:]))
	if off < 8 || off+2 > len(t) {
		return 0
	}
	n := int(bo.Uint16(t[off:]))
	for i := range n {
		e := off + 2 + i*12
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:]) == 0x0112 && bo.Uint16(t[e+2:]) == 3 {
			return int(bo.Uint16(t[e+8:]))
		}
	}
	return 0
}

// orient は、向き o（1〜8）をピクセルに焼き込む。5〜8 は縦と横が入れ替わる
func orient(src *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2: // 左右の反転
				dx, dy = w-1-x, y
			case 3: // 180°
				dx, dy = w-1-x, h-1-y
			case 4: // 上下の反転
				dx, dy = x, h-1-y
			case 5: // 左上と右下を結ぶ線で反転
				dx, dy = y, x
			case 6: // 右へ 90°
				dx, dy = h-1-y, x
			case 7: // 右上と左下を結ぶ線で反転
				dx, dy = h-1-y, w-1-x
			case 8: // 左へ 90°
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return dst
}
