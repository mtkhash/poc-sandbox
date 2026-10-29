# day40: Rust の CLI（ログの集計）

## ステータス

進行中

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
