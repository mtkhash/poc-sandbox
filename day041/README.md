# day41: WebAssembly（画像の加工）

## ステータス

進行中

選んだ写真をブラウザの中でグレー・ぼかしにする処理を、JS・Rust の WASM・Go の WASM で書いて比べる。WASM のメモリ、JS との境界の負担、サーバーとブラウザのどちらで加工するかを確かめる。使い捨ての実験なので `day041/` の中に置く。

## 進め方

1=準備（道具・最小の WASM の大きさ）、2=グレー・ぼかしを JS・Rust・Go で比べる、3=JS との境界、4=WASM のメモリ、5=サーバーで加工する場合、6=まとめ。

```sh
rustup target add wasm32-unknown-unknown
cargo install wasm-bindgen-cli --version 0.2.129   # クレートの wasm-bindgen と同じ版にする
brew install binaryen                              # wasm-opt 133
cd day041 && npm install && node serve.mjs         # http://localhost:8041/（.wasm を application/wasm で返す）
```

## ステップ1: 準備

[hello/](hello/): 最小の WASM を3通りに作り、[run.mjs](hello/run.mjs)（Playwright の Chromium）で呼べるかと読み込みの時間を測った。

- rust-raw: `#[unsafe(no_mangle)] pub extern "C" fn add(a: i32, b: i32) -> i32`。wasm-bindgen なし。数しか受け渡せない
- rust-bindgen: `#[wasm_bindgen] pub fn greet(name: &str) -> String`。`wasm-bindgen --target web` が JS のつなぎを作る
- go: `GOOS=js GOARCH=wasm`。`syscall/js` で `greet` を JS の大域に置き、`select {}` で待つ。読み込みに Go 付属の `wasm_exec.js` が要る

| | .wasm | wasm-opt -Oz 後 | gzip | JS のつなぎ | 読み込み（2・3回目） |
|---|---|---|---|---|---|
| Rust（raw） | 62 B | 55 B | 88 B | なし | 2.1 ms |
| Rust（wasm-bindgen） | 15.4 KB | 13.6 KB | 6.1 KB | 7.0 KB | 9 ms |
| Go | 2.02 MB | 1.88 MB | 575 KB | 17.0 KB | 17〜20 ms |

- raw の中身は `(memory 16)`（64KB×16＝1MB で始まる）と `i32.add` 1つだけ。Rust は使った関数しか入らない
- wasm-bindgen 版の 15KB の大半は `format!` の書式の処理。文字列は JS が UTF-8 にして WASM のメモリへ写す（ステップ3）
- Go は day40 のバイナリと同じく GC・goroutine のスケジューラを抱え、何もしなくても 2MB。gzip しても Rust の約100倍を送る
