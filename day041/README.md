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
img/build.sh                                       # Rust と Go の WASM を web/out/ に作る
node web/bench.mjs                                 # 3つの実装の時間と一致を表にする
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

## ステップ2: グレー・ぼかしを JS・Rust・Go で比べる

同じ計算を3つの言語で書いた。結果をバイト単位で突き合わせるため、整数だけで計算する。

- グレー: `y = (77r + 150g + 29b + 128) >> 8`
- ぼかし: 半径 r の箱型を横 → 縦の2回。和を1つずつずらして足し引きするので、r によらず1画素あたり一定の手間。端は端の画素を繰り返す

| | ファイル | JS との受け渡し |
|---|---|---|
| JS | [web/filters.js](web/filters.js) | `Uint8Array` をそのまま書き換える |
| Rust | [img/rust/src/lib.rs](img/rust/src/lib.rs) | `fn blur(px: Vec<u8>, ..) -> Vec<u8>`。つなぎの JS が WASM のメモリへ写し、結果を写し戻す |
| Go | [img/go/main.go](img/go/main.go) | `js.CopyBytesToGo` で写し、`js.CopyBytesToJS` で新しい `Uint8Array` へ写し戻す |

[bench.html](web/bench.html) で、決まった乱数の画素（xorshift32）を各実装に6回渡し、1回目を捨てた5回の中央値を取った（Chromium・3回測って同じ傾向）。時間は受け渡しのコピーも含む。ぼかしの半径は 10。結果は全部 JS 版と一致した。

| | 1000×750 グレー | 1000×750 ぼかし | 4000×3000（48MB）グレー | 4000×3000 ぼかし |
|---|---|---|---|---|
| JS | 1.5〜1.6 ms | 29 ms | 26 ms | 595 ms |
| Rust（WASM） | 0.8〜0.9 ms | 10.5 ms | 16〜21 ms | 397〜399 ms |
| Go（WASM） | 2.4〜2.5 ms | 63〜66 ms | 35〜40 ms | 986〜991 ms |
| Rust（ネイティブ arm64・参考） | 1.4 ms | 13 ms | 9.1 ms | 385 ms |

- ぼかしは Rust が JS の 1.5〜2.8倍速い。Go は JS より遅く、Rust の 2.5〜6倍かかる
- Rust の WASM は、ぼかしではネイティブとほぼ同じ。4000×3000 のグレーはネイティブの約2倍で、WASM の側の時間は受け渡しの2回のコピー（48MB×2）を含む（内訳はステップ3で分ける）
- 4000×3000 のぼかしは 1000×750 の16倍の画素で、どの実装も約20〜40倍かかる。縦の段は1画素ごとに 16,000 バイト飛ぶので、キャッシュに乗らない（ネイティブでも同じ）

[index.html](web/index.html) で写真を選んで、実装を切り替えて加工できる（[demo.mjs](web/demo.mjs) は 2400×1600 の画像で3つを1回ずつ押す。Rust のぼかし 62ms・JS 160ms・Go 341ms）。
