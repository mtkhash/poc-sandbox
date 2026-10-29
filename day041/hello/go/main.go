// Go（GOOS=js GOARCH=wasm）の最小の WASM。JS から greet を呼べるようにして待ち続ける
package main

import "syscall/js"

func main() {
	js.Global().Set("greet", js.FuncOf(func(this js.Value, args []js.Value) any {
		return "Hello, " + args[0].String() + "!"
	}))
	select {}
}
