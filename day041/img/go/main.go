// 画像の加工（ステップ2）の Go 版。Rust の lib.rs と同じ計算を、JS の大域の関数として置く
package main

import (
	"syscall/js"
	"unsafe"
)

func gray(px []byte) {
	for i := 0; i+3 < len(px); i += 4 {
		y := byte((77*uint32(px[i]) + 150*uint32(px[i+1]) + 29*uint32(px[i+2]) + 128) >> 8)
		px[i], px[i+1], px[i+2] = y, y, y
	}
}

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

func blur(px []byte, w, h, r int) {
	tmp := make([]byte, len(px))
	for y := range h {
		blurLine(px, tmp, y*w*4, 4, w, r)
	}
	for x := range w {
		blurLine(tmp, px, x*4, w*4, h, r)
	}
}

// copyIn・copyOut は JS の Uint8Array と Go のスライスの間で写す（行きと帰りで2回コピー）
func copyIn(v js.Value) []byte {
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

func copyOut(b []byte) js.Value {
	v := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(v, b)
	return v
}

// ステップ3: コピーしない口。Go のスライスの番地を JS に教え、JS は Go のメモリ（instance.exports.mem）を
// 直接見る。bufs に入れておく間は GC が回収しない（Go の GC は動かさないので番地も変わらない）
var bufs = map[int][]byte{}

func main() {
	js.Global().Set("goAlloc", js.FuncOf(func(_ js.Value, a []js.Value) any {
		b := make([]byte, a[0].Int())
		p := int(uintptr(unsafe.Pointer(&b[0])))
		bufs[p] = b
		return p
	}))
	js.Global().Set("goGrayAt", js.FuncOf(func(_ js.Value, a []js.Value) any {
		gray(bufs[a[0].Int()])
		return nil
	}))
	js.Global().Set("goBlurAt", js.FuncOf(func(_ js.Value, a []js.Value) any {
		blur(bufs[a[0].Int()], a[1].Int(), a[2].Int(), a[3].Int())
		return nil
	}))
	js.Global().Set("goFree", js.FuncOf(func(_ js.Value, a []js.Value) any {
		delete(bufs, a[0].Int())
		return nil
	}))
	js.Global().Set("goGrayscale", js.FuncOf(func(_ js.Value, a []js.Value) any {
		px := copyIn(a[0])
		gray(px)
		return copyOut(px)
	}))
	js.Global().Set("goBlur", js.FuncOf(func(_ js.Value, a []js.Value) any {
		px := copyIn(a[0])
		blur(px, a[1].Int(), a[2].Int(), a[3].Int())
		return copyOut(px)
	}))
	select {}
}
