# day40: Rust の CLI（ログの集計）

## ステータス

完了

アクセスログを読んで、状態コード別・パス別の件数と応答時間の分位を出す CLI を Rust で書き、同じものを Go でも書いて比べる。所有権・借用・ライフタイム、`Result` のエラー、GC がないことを、集計のコードの中で確かめる。使い捨ての実験なので `day040/` の中に置く。

## 進め方

1=準備（ログの生成・最小のバイナリ）、2=素直に書いた Rust と Go、3=借用で書き直す、4=`Result` のエラー、5=GC がないこと、6=まとめ。

```sh
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y   # rustc 1.99.1
cd day040/gen && go build -o ../data/gen . && cd ..
./data/gen -n 5000000 > data/access.log             # 500万行・785MB（data/ は git に入れない）
./data/gen -n 100000 -broken 0.01 > data/broken.log # 1% が途中で切れた行
```

## ステップ1: 準備

[gen/](gen/): nginx の combined の形に応答時間（秒）を足した行を、決まった乱数（PCG・種 40）で作る。9種のパスのうち `/api/posts/<ID>`・`/api/users/<ID>` は ID 付きで、パスの種類は 25,006。応答時間は対数正規分布（中央値はパスごとに 1ms〜200ms）。

```
89.235.209.150 - - [29/Oct/2026:00:00:00 +0900] "GET /api/timeline HTTP/1.1" 200 19814 "-" "curl/8.7.1" 0.021
```

`Hello, world!` だけのバイナリの大きさ（macOS arm64）:

| | 既定 | 小さくした時 |
|---|---|---|
| Rust（`cargo build --release`） | 435 KB | 286 KB（`strip`・`opt-level="z"`・`lto`・`panic="abort"`） |
| Go（`go build`） | 2.43 MB | 1.59 MB（`-ldflags="-s -w"`） |

Go はランタイム（GC・goroutine のスケジューラ）を毎回抱えるので、最小でも Rust の約5.5倍。どちらも外へのリンクは libSystem（Go は libresolv も）だけ。

## ステップ2: 素直に書いた Rust と Go

[rust/src/bin/naive.rs](rust/src/bin/naive.rs) と [go/cmd/naive/main.go](go/cmd/naive/main.go)。行を `"` で分け、パス・状態コード・応答時間（ms の整数）を取り出し、状態コード別の件数と、パス別の件数・応答時間の p50/p95/p99（最近接順位法）を出す。Rust は分けた断片を全部 `String` にコピーし、マップのキーも毎回 `clone()` する。

```sh
cd rust && cargo build --release            # 計測の道具は cargo build --release --features count
cd go && go build -o ../data/naive-go ./cmd/naive
/usr/bin/time -l rust/target/release/naive data/access.log
```

2つの出力は `diff` で一致した（`/` が 150万件で p50=5ms・p99=32ms、`/api/login` が p99=1285ms など）。

| 500万行 | 時間（3回） | 最大のメモリ（RSS） | 確保の回数 | バイナリ |
|---|---|---|---|---|
| Rust（素直） | 5.2〜5.7 秒 | 31.7 MB | 8,023万（1行16回） | 559 KB |
| Go（素直） | 1.9〜2.1 秒 | 73.4 MB | 2,018万（1行4回）・GC 140回 | 2.57 MB |

- Rust が2.4倍遅い。`sample` で見ると、時間の **64% が malloc/free**。ハッシュ（既定は DoS に強い SipHash）は2%ほど
- 差は確保の回数。Go の `strings.Split` は元の文字列を指す断片を返し、コピーしない。断片が生きている間は GC が元を残すので、Go は**何も考えずに書いても借用になる**。Rust で同じことをするには、断片がいつまで元を指してよいかをコンパイラに示す必要がある（ステップ3）
- メモリは Rust が半分以下。両方とも応答時間の配列（500万×4B＝20MB）が大半で、Go は GC が次に片付けるまでのゴミを抱える分（`GOGC=100` で生きている量の約2倍まで）だけ多い

## ステップ3: 借用で書き直す

4つの版を足した。出力はどれも naive と一致した。

- [borrow.rs](rust/src/bin/borrow.rs): 行の `String` を1つだけ持って `read_line` で使い回し、断片は [lib.rs](rust/src/lib.rs) の `parse(line: &str) -> Option<(&str, u16, u32)>` で借りる。マップは `get_mut(path)` で借りたまま引き、初めてのパスの時だけ `to_string()` する
- [whole.rs](rust/src/bin/whole.rs): ファイルを `read_to_string` で丸ごと読み、キーまで `&str` で借りる（`struct Agg<'a> { by_path: HashMap<&'a str, Stat> }`）
- [bytes.rs](rust/src/bin/bytes.rs): 行を `&[u8]` のまま扱い（UTF-8 を確かめない）、区切りを `memchr` クレート（SIMD）で探す
- [go/cmd/borrow](go/cmd/borrow/main.go): `sc.Bytes()` と `bytes.IndexByte` で同じ工夫をした Go。`m[string(b)]` は引くだけならコピーされない

| 500万行 | 時間（3回） | 最大のメモリ | 確保の回数 |
|---|---|---|---|
| Rust naive | 5.2〜5.7 秒 | 31.7 MB | 8,023万 |
| Rust borrow | 0.98〜1.08 秒 | 33〜34 MB | 15.6万 |
| Rust whole | 1.26〜1.56 秒 | 839〜859 MB | 13.1万 |
| Rust bytes | **0.67〜0.71 秒** | **32〜37 MB** | — |
| Go naive | 1.9〜2.1 秒 | 73.4 MB | 2,018万・GC 140回 |
| Go borrow | **0.72〜0.75 秒** | 56〜59 MB | 20.7万・GC 9回 |

キーまで `&str` にしてバッファを使い回すと、コンパイラが止める（E0502: `cannot borrow 'line' as mutable because it is also borrowed as immutable`）。`line.clear()` と次の `read_line` が、マップのキーが借りている中身を書き換えるため。Go ならこの形でもキーが壊れる（`sc.Bytes()` は次の `Scan` で上書き）が、`string(b)` がコピーするので起きない。

関数の中で読んだ文字列を借りたマップを返すと E0515（`cannot return value referencing local variable 'text'`）。`fn load(path: &str) -> HashMap<&str, Stat>` はライフタイムの省略で「返す `&str` は引数 `path` の中を指す」と読まれ、実際には関数の中の `text` を指すので食い違う。whole.rs は `text` を `main` が持ち、`aggregate(text: &str) -> Agg<'_>` と借りた先を引数に結び付けて通した。

borrow の時間を `sample` で見ると、約4割が標準の `memchr_aligned`（SIMD でない区切りの探索）、約13%が `from_utf8`（`read_line` が毎行 UTF-8 を確かめる）。`&str` は「中身は正しい UTF-8」という型の約束で、その確認の分を払う。Go の `string` は約束しない。bytes で同じ条件にすると Go と並び、**速さの差は言語ではなく、した仕事の差**だった。whole は 785MB を読み切るまで集計が始まらず、ページを確保する分だけ遅い。

## ステップ4: `Result` のエラー

[logsum.rs](rust/src/bin/logsum.rs) と [go/cmd/logsum](go/cmd/logsum/main.go)。壊れた行は飛ばして数え（最初の3行だけ stderr に出す）、`--strict` なら最初の1行で止める。行の形の違いは [lib.rs](rust/src/lib.rs) の `parse_bytes(line) -> Result<_, ParseError>`（`enum ParseError { NoRequest, NoPath, BadStatus(String), BadLatency(String) }`）が返し、`cargo test` で確かめた。CLI 全体のエラーは `enum AppError` にまとめ、`main` が終了コードに変える。`impl From<io::Error> for AppError` があるので、読み込みの `read_until(..)?` はそのまま `AppError::Read` になって上へ返る。

| 場合 | Rust | Go | 終了コード |
|---|---|---|---|
| broken.log | `飛ばした行: 967 / 100000`・残りを集計 | 同じ | 0 |
| `--strict` | `474 行目: リクエストを囲む " がない` | 同じ | 3 |
| ファイルがない | `data/nope.log を開けない: No such file or directory (os error 2)` | `open data/nope.log: no such file or directory` | 1 |
| ディレクトリ | `読み込みに失敗: Is a directory (os error 21)` | `読み込みに失敗: read data: is a directory` | 1 |
| 引数なし | 使い方 | 使い方 | 2 |

Go は `errors.Is`（決まったエラーの値か）・`errors.As`（`*LineError` の型か）で終了コードを選ぶ。Rust は `match` で `AppError` の全部の場合を書かないとコンパイルが通らない。

**`| head` で Rust が panic した**。`println!` は書けないと panic し（`failed printing to stdout: Broken pipe`・終了コード101）、Go は SIGPIPE で黙って終わる（141）。Rust は起動時に SIGPIPE を無視する設定にし、書き込みのエラー（EPIPE）として返すため。`print_report` を `writeln!(out, ..)?` で `io::Result` を返す形にし、`logsum` では `ErrorKind::BrokenPipe` を成功として終えた。

エラーを確かめ忘れた時:

| 書き方 | Rust | Go |
|---|---|---|
| 結果を捨てる（`flush()`・`w.Flush()`） | 警告 `unused Result that must be used` | `go build`・`go vet` とも通る |
| エラーを見ずに中身を使う | コンパイルエラー（`Result` に `metadata` がない） | 通り、実行して nil ポインタで panic |

Rust の `Result` は中身を取り出すのに `?`・`match`・`unwrap` のどれかを書く必要があり、確かめないことを選ぶ時もそれがコードに残る。行数は Rust 114 行（`ParseError` と `parse_bytes` は lib.rs に別）・Go 189 行（Go は `parse` の `return nil, 0, 0, &ParseError{..}` と `if err != nil` が多い）。

## ステップ5: GC がないこと

### Go の GC

`GOGC`（生きている量の何%増えたら GC するか）を変え、`GODEBUG=gctrace=1` で GC の回数と止まった時間（STW、各回の始めと終わりの2回の合計）を見た。

| 500万行 | `GOGC` | GC | STW の合計 | 時間 | 最大のメモリ |
|---|---|---|---|---|---|
| Go logsum（ゴミが少ない） | 25 | 30回 | 1.0〜1.3 ms | 0.81〜0.98 秒 | 48 MB |
| | 100（既定） | 9〜10回 | 0.3 ms | 0.81〜0.86 秒 | 52〜55 MB |
| | 400 | 2〜3回 | 0.14〜0.18 ms | 0.82〜0.98 秒 | 69〜70 MB |
| | off | 0回 | 0 | 0.91〜0.96 秒 | 81〜95 MB |
| Go naive（1行4回の確保） | 25 | 596回 | 18.6 ms | 2.14 秒 | 54 MB |
| | 100（既定） | 139回 | 5.4 ms | 1.89 秒 | 74 MB |
| | 400 | 34回 | 1.0 ms | 1.91 秒 | 150 MB |
| | off | 0回 | 0 | 2.47 秒 | 670 MB |
| | off＋`GOMEMLIMIT=40MiB` | 2,613回 | — | 3.80 秒 | 65 MB |

- ゴミを出さない書き方では、GC は10回・計0.3ms で、止めても速くならない。生きている量は 13→20→27MB と応答時間の配列の分だけ伸びる
- ゴミが多いと `GOGC` がメモリと CPU の交換になる。off は 670MB まで膨らみ、ページを確保する分だけかえって遅い。`GOMEMLIMIT` を必要な量より下にすると GC が回り続けて2倍遅くなる
- STW は1回 0.02ms 前後で、GC の仕事の大半はプログラムと並んで動く（`gctrace` の `0.020+0.46+0.014 ms` の真ん中）。Go の GC の重さは止まる時間ではなく、CPU とメモリの余裕の分

### 並列

[par.rs](rust/src/bin/par.rs) と [go/cmd/par](go/cmd/par/main.go)。ファイルをバイトの範囲で N 個に分け（各ワーカーは `start-1` から最初の改行までを捨てて行頭から読む）、ワーカーごとに自分のマップへ集計し、最後に1つのスレッドで足す。マップを共有しないのでロックは要らない。出力は全部 naive と一致し、broken.log でも 967 行を飛ばした。

| 500万行（8コア＝性能4＋効率4） | 1 | 2 | 4 | 8 |
|---|---|---|---|---|
| Rust（`thread::scope`） | 0.65〜0.67 秒・45〜51 MB | 0.39 秒・61〜63 MB | 0.26 秒・70〜73 MB | 0.25 秒・80〜90 MB |
| Go（goroutine） | 0.75〜0.76 秒・58 MB | 0.46 秒・67〜69 MB | 0.32〜0.33 秒・95〜101 MB | 0.29〜0.30 秒・114〜123 MB |

性能コアの4本までは速くなり、効率コアを足した8本はほぼ変わらない。メモリはワーカーごとのマップと、足す時に配列を写す分だけ増え、Go はさらに GC の余裕の分が乗る。

スレッドをまたぐ誤りを、Rust はコンパイルで止める:

| 書き方 | Rust | Go |
|---|---|---|
| `thread::spawn` で関数の変数を借りる | E0373（`closure may outlive the current function, but it borrows 'path'`） | GC が残すので問題ない |
| 2つのスレッドが同じマップに書く | E0499（`cannot borrow 'counts' as mutable more than once at a time`） | build・vet は通り、実行で `fatal error: concurrent map writes`（`-race` なら DATA RACE） |
| スレッドに安全でない型（`Rc`）を渡す | E0277（`Rc<Vec<i32>> cannot be sent between threads safely`、`Send` がない） | 区別がない |

`thread::scope` の中で作ったスレッドは scope を抜ける前に必ず終わるので、`spawn` では止められる `&path` の借用が通る。共有して書きたい時は `Arc<Mutex<..>>` で包む必要があり、ロックの位置が型に出る。

## ステップ6: まとめ

| 500万行・785MB | Rust | Go |
|---|---|---|
| 素直に書いた時 | 5.2〜5.7 秒（1行16回コピー） | 1.9〜2.1 秒（`Split` は元を指す） |
| 同じ工夫をした時（1本） | 0.67〜0.71 秒・32〜37 MB | 0.72〜0.75 秒・56〜59 MB |
| 4本の並列 | 0.26 秒・70〜73 MB | 0.32〜0.33 秒・95〜101 MB |
| CLI のバイナリ（logsum） | 548 KB | 2.60 MB |
| 借りた断片の寿命 | コンパイラが検査（E0502・E0515） | GC が残す |
| エラーの確かめ忘れ | 警告・コンパイルエラー | build・vet を通り、実行時に panic |
| スレッドをまたぐ誤り | コンパイルエラー（E0373・E0499・E0277） | 実行時の fatal か `-race` |
| `\| head` で読み手が閉じる | 書き込みのエラー（`println!` は panic） | SIGPIPE で黙って終わる |

- 速さは、した仕事（コピー・UTF-8 の確認・探索の実装）で決まり、同じ仕事なら Rust と Go はほぼ並ぶ。素直に書いた時に速いのは Go で、Rust は借用を考えて書いて初めて速くなる
- 差が残るのはメモリ（Go は GC の余裕の分だけ多い）と、誤りに気づく時（Rust はコンパイル時、Go は実行時とリンター）
- **使い分け**: 書く速さ・読みやすさ・ネットワークのサーバーなら Go（day25〜の SNS の API はこのまま）。メモリの上限が厳しい所・GC の余裕を払えない所（組み込み・ブラウザの WASM・大量のデータを1台で回す CLI）・誤りを実行前に潰したい並列の処理なら Rust

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Rust は Go より速いか | 素直に書くと2.4倍遅く、同じ工夫をするとほぼ並ぶ（1本で 0.67 対 0.73 秒） |
| 所有権・借用で何が変わるか | コピーをやめると確保が 8,023万→15.6万回・5倍速。借りた断片が書き換わる・消える書き方は E0502・E0515 で止まる |
| ライフタイムはいつ書くのか | 借りたものを持つ構造体（`Agg<'a>`）だけ。関数は省略規則で引数に結び付く |
| `Result` で何が楽になるか | `?` と `From` で上へ渡すのが1文字。確かめ忘れはコンパイラが止める。代わりに `\| head` の EPIPE まで自分で扱う |
| GC がないとどうなるか | メモリが少ない（33 対 57MB）。Go もゴミを出さなければ GC は計0.3ms で、`GOGC` はメモリと CPU の交換 |
| 並列は書きやすいか | 分けて最後に足す形なら両方とも素直。Rust はスレッドをまたぐ誤りをコンパイルで止める |

## 後片付け

`data/`（生成したログ・Go のバイナリ。git に入れていない）を消した。Rust のツールチェーン（rustup）は day41（WebAssembly）で使うので残す。消す時は `rustup self uninstall`。
