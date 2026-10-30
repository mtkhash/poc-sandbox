# day41: WebAssembly（画像の加工）

## ステータス

完了

選んだ写真をブラウザの中でグレー・ぼかしにする処理を、JS・Rust の WASM・Go の WASM で書いて比べる。WASM のメモリ、JS との境界の負担、サーバーとブラウザのどちらで加工するかを確かめる。使い捨ての実験なので `day041/` の中に置く。

## 進め方

1=準備（道具・最小の WASM の大きさ）、2=グレー・ぼかしを JS・Rust・Go で比べる、3=JS との境界、4=WASM のメモリ、5=サーバーで加工する場合、6=まとめ。

```sh
rustup target add wasm32-unknown-unknown
cargo install wasm-bindgen-cli --version 0.2.129   # クレートの wasm-bindgen と同じ版にする
brew install binaryen                              # wasm-opt 133
cd day041 && npm install && node serve.mjs         # http://localhost:8041/（.wasm を application/wasm で返す）
img/build.sh && bound/build.sh                     # Rust と Go の WASM を web/out/ に作る
node web/bench.mjs [bench.html|copy.html|bound.html] # 測って表にする
(cd server && go build -o ../out-server .) && ./out-server  # ステップ5。day041/ から起動（:8042 で web/ も配る）
node web/makephoto.mjs && node web/server.mjs      # テスト用の写真を作り、回線を絞って比べる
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

## ステップ3: JS との境界

### 画像のコピーをなくす

[lib.rs](img/rust/src/lib.rs) に `struct Buf { px: Vec<u8> }` を足した。置き場を WASM のメモリに持ち、JS は `new Uint8Array(memory.buffer, buf.ptr(), n)` のビューで直接書き込み、`buf.blur(..)` の後に同じ場所を読む。Go は [main.go](img/go/main.go) の `goAlloc` がスライスの番地を返し、JS は `instance.exports.mem` を同じように見る（`bufs` のマップに入れておく間は GC が回収しない）。[copy.html](web/copy.html) で測った。結果は全部 JS 版と一致した。

| 4000×3000 | コピーする口（ステップ2） | ビューに書く | 計算だけ |
|---|---|---|---|
| Rust グレー | 20.6 ms | 1.8 ms | 9.9 ms |
| Go グレー | 47.5 ms | 1.7 ms | 26.4 ms |
| Rust ぼかし | 398 ms | 1.9 ms | 386 ms |
| Go ぼかし | 1,037 ms | 1.6 ms | 1,016 ms |

- 48MB をビューに `set` するのは 1.8ms。コピーする口との差（グレーで Rust 約9ms・Go 約19ms）は、WASM の中での確保と、結果を新しい `Uint8Array` に写し戻す分
- 計算だけなら Rust のグレーは 9.9ms でネイティブ（9.1ms）と並ぶ。ぼかしは計算が重いので、コピーの有無はほとんど効かない
- **メモリが伸びるとビューは使えなくなる**。200MB の `Buf` を作るとメモリが 1,575 → 4,776 ページ（64KB 単位）に伸び、前に作ったビューは `byteLength` が 0（`buffer.detached` が true）になった。ビューは呼ぶたびに作り直す（wasm-bindgen のつなぎも `byteLength === 0` を見て作り直している）

### 境界の1回あたりの重さ

[bound/](bound/) に測定用の Rust（web-sys）と Go を置き、[bound.html](web/bound.html) で測った（2回で同じ傾向）。

| 1回あたり | JS | Rust（WASM） | Go（WASM） |
|---|---|---|---|
| 数 `add(i, 1)` | 5 ns | 9 ns | 5,600 ns |
| 文字列 ASCII 10字 | （`TextEncoder` で 470 ns） | 36 ns | 6,600 ns |
| 文字列 日本語まじり 10字 | （840 ns） | 311 ns | 8,400 ns |
| DOM の div 1個（作る・文字・足す） | 380〜440 ns | 670〜770 ns | 6,500 ns |

- JS から Rust の関数を呼ぶ境界は数ns。数だけなら JS の関数とほとんど変わらない
- 文字列は中身しだい。つなぎの JS は1文字ずつ見て ASCII ならそのまま WASM のメモリへ書き、ASCII でない文字が出ると置き場を3倍に取り直して `TextEncoder.encodeInto` で変換する。日本語まじりは ASCII の約9倍
- DOM を Rust から触ると、JS の約2倍。要素は JS の側の表に置いて番号で受け渡す
- Go は何を呼んでも 1回 5〜8µs で、Rust の数百倍。JS から Go の関数を呼ぶたびに、止まっている Go のランタイムを起こして goroutine に処理を渡す（`wasm_exec.js` の `_resume`）

### p5 の形の描画（円 5,000 個・800×600）

| 1フレーム | ms |
|---|---|
| JS から Canvas に1つずつ | 9.5〜9.6 |
| Rust から Canvas に1つずつ（web-sys） | 9.9 |
| Go から Canvas に1つずつ | 23.4〜23.7 |
| Rust が自分の画素の箱に描き、`putImageData` を1回 | **2.8**（描く 2.7・渡す 0.1） |

- Canvas を1つずつ呼ぶ形では、時間の大半は Canvas の描画で、Rust にしても速くならない（1フレーム 2万回の境界で +0.4ms）。Go は境界の重さで2.5倍
- 自分で描いて1回で渡すと 3.4倍速い。ただし Canvas のような縁のなめらかさ（アンチエイリアス）がなく、画素は一致しない。描く仕事を全部自分で持つ代わりに速い

## ステップ4: WASM のメモリ

[mem.html](web/mem.html) でメモリ（`memory.buffer.byteLength`）の伸び方を、[memlimit.html](web/memlimit.html)（[memlimit.mjs](web/memlimit.mjs) が実装ごとに新しいページで開く）でどこまで確保できるかを見た。

| | Rust | Go |
|---|---|---|
| 読み込んだ直後 | 1 MB | 3 MB |
| 200MB を確保 | 201 MB | 203 MB |
| 解放した | 201 MB | 203 MB |
| もう一度 200MB | 201 MB | 403 MB |
| 48MB をコピーして加工 1・2回目 | 201 MB | 403 MB |
| 同じく 5・10・20回目 | 201 MB | 450 MB |

- **WASM のメモリは伸びるだけで縮まない**（`memory.grow` はあっても縮める命令がない）。解放した分は、中の確保の仕組みが次に使い回す
- Rust は `free()` の時点で返すので、次の 200MB も20回の 48MB も同じ場所に収まる
- Go は `goFree` でマップから外しても GC が回るまで残るので、すぐの 200MB は新しく伸ばした。加工を繰り返すと 450MB で落ち着く（GC が回り始める）

上限（Chromium・64ビットの Mac）:

| 確かめたこと | 結果 |
|---|---|
| JS から `WebAssembly.Memory` を `grow` | 4GB（65,536 ページ）まで伸びた。wasm32 の番地は32ビットなのでここが天井 |
| Rust で 1つの `Vec` に 2GB＋64KB | メモリを伸ばさずに `RuntimeError: unreachable`。1つの確保は `isize::MAX`（wasm32 で約2GB）まで。`panic = "abort"` なのでメッセージは出ない |
| Rust で 1GB を2つ | 成功（2,049MB）。0.5〜1.99GB を順に確保・解放した後は 3,575MB まで伸び、失敗の後も 1MB の確保はできた |
| Go で 0.5・1・1.5GB を順に確保・解放してから 2GB | `out of memory: cannot allocate 2147483648-byte block (3221618688 in use)` でプログラムごと終わり、以後は `Go program has already exited` |

Go は GC がまだ回収していない 3GB を抱えたまま 2GB を求めて天井を超えた。Go の WASM で大きな画像を扱う時は、上限が 4GB でも、GC の余裕の分だけ早く尽きる。

## ステップ5: サーバーで加工する場合

[server/main.go](server/main.go): `POST /blur` は JPEG を受け取り、デコード → RGBA に変換 → 同じぼかし → JPEG（品質90）にして返す。`POST /blur-raw` は RGBA のまま受け取って返す。各段の時間は `Server-Timing` ヘッダーで返す。ページも同じサーバーから配る（CORS を要らなくするため。`.wasm` は `mime.AddExtensionType` で `application/wasm` を登録しないと `text/plain` になる）。

[makephoto.mjs](web/makephoto.mjs) で 4000×3000 の JPEG（1.74MB）を作り、[server.html](web/server.html) で「写真をぼかして画面に出すまで」を3回ずつ測った（中央値）。回線は [server.mjs](web/server.mjs) が CDP の `Network.emulateNetworkConditions`（DevTools の絞りと同じ）で絞る。

ブラウザ（Rust の WASM）: デコード 51〜57ms ＋ ぼかし 387〜411ms ＋ 描く 3ms ＝ **440〜470ms**。回線によらない。保存・送信のために JPEG に戻すと +48〜53ms（449KB）。

サーバー（Go）の処理は、デコード 98〜138ms ＋ RGBA 34〜41ms ＋ ぼかし 404〜414ms ＋ エンコード 148〜150ms ＝ 約700ms。

| 回線 | ブラウザ | サーバー（JPEG） | 内訳: 上り | 処理 | 下り・往復 | 画面のデコード | サーバー（RGBA 48MB のまま） |
|---|---|---|---|---|---|---|---|
| 絞らない | 470 ms | 732 ms | 2 ms | 697 ms | 3 ms | 27 ms | 1,668 ms |
| 100Mbps・20ms | 440 ms | 915 ms | 148 ms | 700 ms | 43 ms | 23 ms | 8,989 ms |
| 10Mbps・50ms | 447 ms | 2,656 ms | 1,472 ms | 713 ms | 418 ms | 49 ms | — |
| 上り2Mbps・下り10Mbps・100ms | 445 ms | 8,485 ms | 7,298 ms | 739 ms | 418 ms | 41 ms | — |

- 回線を絞らなくても、ブラウザのほうが速い。ぼかしの時間は同じ（約400ms）で、サーバーは JPEG のデコード・エンコードを自分でする分（約290ms）が重い。ブラウザのデコードは `createImageBitmap` が速い（約50ms）
- 回線が遅いほど差が開き、上りが遅い（モバイルの回線に多い形）と 19倍。時間の大半は 1.74MB の上り
- 画素のまま送ると、48MB を往復するので絞らなくても 1.7秒、100Mbps で 9秒。送る形は圧縮したもの（JPEG）にする
- サーバーで加工すると、1枚ごとにサーバーの CPU を約700ms 使う。ブラウザで加工すると、その分を利用者の端末が持つ
- 写真をどのみちサーバーに保存する（day3 のアップローダー・SNS の投稿）なら、上りは避けられない。その時もブラウザでぼかして JPEG に戻してから送ると 449KB で、元の 1.74MB より上りが軽い

## ステップ6: まとめ

| | JS | Rust（WASM） | Go（WASM） |
|---|---|---|---|
| 最小の大きさ（gzip） | — | 88 B（数だけ）・6.1 KB（文字列） | 575 KB |
| ぼかし 4000×3000 | 595 ms | 397 ms（計算だけなら 386 ms・ネイティブ 385 ms） | 986 ms |
| 境界 1回（数） | 5 ns | 9 ns | 5,600 ns |
| DOM の div 1個 | 380〜440 ns | 670〜770 ns | 6,500 ns |
| 円 5,000 個を Canvas に1つずつ | 9.5 ms | 9.9 ms | 23.4 ms |
| 解放した後のメモリ | — | 使い回す（201 MB のまま） | GC が回るまで残る（403〜450 MB） |
| 確保の上限 | — | 1つの `Vec` は約2GB | GC 前のゴミ込みで 4GB を超えると、プログラムごと終わる |

- WASM が効くのは、大きなデータを1回渡して重い計算をさせる所。DOM や Canvas を細かく呼ぶ所は JS と同じか遅いので、窓口と UI は JS に残す
- 境界では「コピーを減らす」（WASM のメモリを JS のビューで見る）、回線では「量を減らす」（JPEG で送る）が効く
- Go の WASM は、2MB の大きさ・1回 5µs の境界・GC のメモリで、ブラウザには向かない。ブラウザで重い計算をするなら Rust（か JS）
- どこで加工するかは計算の速さでは決まらない。回線（上りが遅いほどブラウザ）・誰の CPU を使うか・結果を信用する必要があるか（あればサーバー）で決める

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| WASM は JS より速いか | Rust は重い計算で 1.5〜2.8倍速く、ネイティブとほぼ同じ。軽い計算・細かい呼び出しでは差がないか遅い |
| JS との境界の負担 | Rust は1回数ns〜数百ns（文字列は中身しだい、日本語は ASCII の約9倍）。48MB の受け渡しは約9ms で、ビューで見れば 1.8ms。Go は1回 5〜8µs |
| WASM のメモリ | 伸びるだけで縮まない。上限 4GB。メモリが伸びると古いビューは長さ0になる |
| Go と Rust のどちらで WASM にするか | Rust。Go は大きさ・境界・速さ・メモリのどれでも不利 |
| サーバーとブラウザのどちらでやるか | 4000×3000 のぼかしは、絞らない回線でもブラウザが速い（470 対 732ms）。上り 2Mbps では 19倍の差 |

## 後片付け

立てたサーバー（`node serve.mjs`・`out-server`）を止め、git に入れていない生成物（`web/out/`・`web/photo.jpg`・`out-server`・`target/`・`node_modules/`）を消した。Rust の道具（rustup・wasm-bindgen-cli・Homebrew の binaryen）も消した（`rustup self uninstall`・`brew uninstall binaryen`）。再現する時は「進め方」のコマンドで入れ直す。
