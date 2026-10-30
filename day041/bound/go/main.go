// ステップ3: Rust の bound と同じ口の Go 版（syscall/js）
package main

import (
	"math"
	"strconv"
	"syscall/js"
)

var colors = []any{"#e66", "#69f", "#6c6", "#fc3"}

func main() {
	g := js.Global()
	g.Set("goAdd", js.FuncOf(func(_ js.Value, a []js.Value) any { return a[0].Int() + a[1].Int() }))
	g.Set("goStrLen", js.FuncOf(func(_ js.Value, a []js.Value) any { return len(a[0].String()) }))
	g.Set("goMakeDivs", js.FuncOf(func(_ js.Value, a []js.Value) any {
		doc := g.Get("document")
		for i := range a[1].Int() {
			div := doc.Call("createElement", "div")
			div.Set("textContent", "item "+strconv.Itoa(i))
			a[0].Call("appendChild", div)
		}
		return nil
	}))
	g.Set("goDrawCanvas", js.FuncOf(func(_ js.Value, a []js.Value) any {
		ctx := a[0]
		ctx.Set("fillStyle", "#fff")
		ctx.Call("fillRect", 0, 0, 800, 600)
		s := uint32(7)
		next := func() uint32 { s ^= s << 13; s ^= s >> 17; s ^= s << 5; return s }
		for range a[1].Int() {
			x, y, r, c := next()%800, next()%600, 5+next()%16, next()%4
			ctx.Set("fillStyle", colors[c])
			ctx.Call("beginPath")
			ctx.Call("arc", x, y, r, 0, 2*math.Pi)
			ctx.Call("fill")
		}
		return nil
	}))
	select {}
}
