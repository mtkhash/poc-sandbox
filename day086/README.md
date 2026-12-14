# day86 データ分析（DuckDB・Parquet と PostgreSQL）

day53 のログ（`gen.mjs` で 1,000 万行）と SNS の DB を、DuckDB + Parquet（列の形）と PostgreSQL（行の形）に置き、大きさ・集計の速さ・1 行の操作を比べる。使い捨ての実験なので `day086/` の中に置く。

ステップ: 1=準備と大きさ、2=集計の速さ、3=読む量を減らす仕組み、4=1 行を引く・1 人分を消す、5=SNS の DB を DuckDB から読む、6=まとめ

## ステータス

進行中

```sh
docker compose up -d --build   # PostgreSQL 18（shared_buffers 1GB）と DuckDB 2.0.1 の CLI。どちらも Docker の VM（8 CPU・4GB）の中
docker compose exec -T duck node gen.mjs /data/logs.ndjson 10000000   # 7 日に散らした 1,000 万行（53 秒）
docker compose exec -T duck sh step1.sh > step1.txt
docker compose exec -T duck sh step2.sh > step2.txt      # 3 本の集計 × 6 通りの置き方（3 回の真ん中）
docker compose exec -T duck sh step2-q1.sh > step2-q1.txt  # Q1 を 11 回と、Q2 の PG の計画
```

## ステップ1: 準備と大きさ

[step1.sh](step1.sh) で、NDJSON（1 行 281 バイト）を各形に置いた（[step1.txt](step1.txt)）。

| 形 | 大きさ | NDJSON に対して | 書く時間 |
|---|---|---|---|
| NDJSON | 2,808MB | 1 | — |
| NDJSON を gzip | 553MB | 1/5.1 | 47.6 秒（1 CPU） |
| CSV | 1,528MB | 1/1.8 | 6.0 秒 |
| PostgreSQL の表（索引なし） | 1,697MB | 0.60（1 行 170 バイト） | COPY 24.7 秒 + VACUUM ANALYZE 4.1 秒 |
| Parquet（圧縮なし） | 1,123MB | 1/2.5 | 7.4 秒 |
| Parquet（snappy） | 728MB | 1/3.9 | 6.1 秒 |
| Parquet（zstd） | 437MB | 1/6.4（1 行 44 バイト） | 6.4 秒 |
| DuckDB のファイル | 449MB | 1/6.3 | NDJSON から 9.3 秒 |

Parquet（zstd）の列ごと（行グループ 84 個、1 つ約 12 万行）:

| 列 | 圧縮後 | 割合 | 符号化 |
|---|---|---|---|
| trace_id | 184MB | 42% | PLAIN |
| span_id | 97MB | 22% | PLAIN |
| body | 53MB | 12% | PLAIN |
| path | 31MB | 7% | PLAIN |
| ts | 29MB | 7% | PLAIN |
| user_id | 20MB | 5% | 辞書 |
| 残り 6 列（service・status など） | 22MB | 5% | 辞書 |

- 大きさを決めるのはランダムな ID。trace_id・span_id で Parquet の 64%。16 進は 1 文字 4 ビットの情報なので zstd で約 1/2（360MB → 184MB）にしかならない。ID を除く 10 列は 156MB で NDJSON の約 1/18。種類の少ない列は辞書の番号になりほぼ消える（day53 の「ID は ES の索引の 42%」と同じ）
- NDJSON は項目名と記号が 1 行約 120 バイトあり、PG の行の見出し（約 24 バイト）と行の位置（4 バイト）より大きい。それでも PG は Parquet（zstd）の 3.9 倍。すぐ書き換えられるよう、2KB 未満の値は圧縮せずに置く
- ts は DuckDB 2.0.1 の既定で DELTA を使わず PLAIN + zstd で、8 バイトが約 2.9 バイト
- Parquet は 8 CPU で 6 秒で書ける。PG の COPY は行ごとの版の情報と WAL で 25 秒

## ステップ2: 集計の速さ

[step2.sh](step2.sh) で 3 本の集計を測った（[step2.txt](step2.txt)、3 回の真ん中、ms）。Q3 の上位は PG と DuckDB で同じ。

| 置き方 | Q1 status ごとの件数 | Q2 1 時間 × ルートの p95 | Q3 ERROR の多い user_id 上位 10 |
|---|---|---|---|
| PostgreSQL の表（5 並列） | 472 | 4,239 | 502 |
| DuckDB × Parquet（zstd） | 38 | 307 | 20 |
| DuckDB × Parquet（snappy） | 26 | 300 | 20 |
| DuckDB × 自前のファイル | 15 | 255 | 11 |
| DuckDB × CSV | 1,656 | 1,143 | 606 |
| DuckDB × NDJSON | 2,755 | 1,407 | 1,924 |

Q1 を 11 回（[step2-q1.sh](step2-q1.sh)）: PG は 512〜2,217ms（真ん中 1,070）、DuckDB × Parquet（zstd）は 19〜59ms（真ん中 22）。約 27〜49 倍。

- 差を桁で広げたのは、キャッシュに載るかどうか。Q1 で PG が読む 207,000 ページ（1.6GB）のうち、shared_buffers（1GB）に当たるのは 55,000 で、74% は毎回外から読む（VM は 4GB）。PG の時間のぶれもこれによる。DuckDB が Q1 で読むのは status の列の 2MB
- Q2 の PG は、`percentile_cont` を並列で途中まで集められず、5 ワーカーが 1,000 万行を並べ替えてディスクに約 55MB ずつ書き出し、1 プロセスで集計する。`avg` でも 3.2 秒（計画は並列なし）。NDJSON を直接読む DuckDB（1.4 秒）より遅い
- CSV・NDJSON は毎回文字を解析して 0.6〜2.8 秒。Parquet に変える 6 秒は、集計 2〜3 回で元が取れる。zstd と snappy は読む量が数 MB なので差がない
