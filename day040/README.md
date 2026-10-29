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
