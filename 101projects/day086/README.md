# day86 データ分析（DuckDB・Parquet と PostgreSQL）

day53 のログ（`gen.mjs` で 1,000 万行）と SNS の DB を、DuckDB + Parquet（列の形）と PostgreSQL（行の形）に置き、大きさ・集計の速さ・1 行の操作を比べる。使い捨ての実験なので `day086/` の中に置く。

ステップ: 1=準備と大きさ、2=集計の速さ、3=読む量を減らす仕組み、4=1 行を引く・1 人分を消す、5=SNS の DB を DuckDB から読む、6=まとめ

## まとめ

```
集計     : 多くの行の数列なら Parquet が PG の 27〜49 倍。差は読む量と、メモリに載るかで決まる
絞る     : 索引で 6 万行に絞れば PG の B-tree も同じ速さ。全列を返すと Parquet が遅い
並び順   : min/max で飛ばすのは書いた順が揃っている時だけ。Parquet は書き手が決め、PG のページは決められない
1 件     : 1 行を引くのは PG が約 1,000 倍、1 人分を消すのは約 10 倍速い。代わりに索引が大きい
大きさ   : 決めるのはランダムな ID。列の形でも縮まない
置き場所 : PG の外で集計する得は、別の CPU で動かして初めて出る
```

| 1,000 万行のログ | PostgreSQL（行の形） | DuckDB + Parquet（列の形） |
|---|---|---|
| 大きさ | 1.7GB（+ trace_id の索引 563MB） | 437MB |
| 書く | COPY 25 秒 | 6 秒（8 CPU） |
| status ごとの件数 | 0.5〜2.2 秒 | 19〜59 ms |
| 1 時間 × ルートの p95 | 4.2 秒 | 0.3 秒 |
| 1 時間分（索引・時刻順） | 5.5 ms（B-tree） | 5.0 ms |
| trace_id で 1 行 | 0.1 ms（B-tree） | 119 ms |
| 1 人分（約 1,000 行）を消す | 1.2〜1.8 秒 | 15〜22 秒（書き直し） |

SNS の正本は PG のまま、集計は Parquet に書き出して別のマシンの DuckDB で読むのがよい。1.5 秒で書き出せ、集計は 18 倍速い。代わりにデータは書き出した時点のものになる。今の値が要る時だけ ATTACH を使う（速さは PG で直接と同じ）。ログは day53 の Loki・ES に置いたまま、集計したい分を Parquet に落とす。

| 選び方 | 向くもの |
|---|---|
| PostgreSQL | 今の 1 件を読む・書く・消す、同時に多く書く |
| DuckDB + Parquet | 後から何度も多くの行を集計する、少し古くてよい、ファイルを置くだけで済ませたい |
| DuckDB × ATTACH | 今の値で 1 回だけ集計する（PG に同じだけ負荷がかかる） |

## ステータス

完了

```sh
docker compose up -d --build   # PostgreSQL 18（shared_buffers 1GB）と DuckDB 2.0.1 の CLI。どちらも Docker の VM（8 CPU・4GB）の中
docker compose exec -T duck node gen.mjs /data/logs.ndjson 10000000   # 7 日に散らした 1,000 万行（53 秒）
docker compose exec -T duck sh step1.sh > step1.txt
docker compose exec -T duck sh step2.sh > step2.txt      # 3 本の集計 × 6 通りの置き方（3 回の真ん中）
docker compose exec -T duck sh step2-q1.sh > step2-q1.txt  # Q1 を 11 回と、Q2 の PG の計画
docker compose exec -T duck sh -c 'mkdir -p /data/tmp && sh step3.sh' > step3.txt   # 1 時間分: 時刻順・ばらばらの Parquet、PG の索引なし・B-tree・BRIN
docker compose exec -T duck sh step3-cluster.sh > step3-cluster.txt               # CLUSTER で並べ直して BRIN を測り直す
docker compose exec -T duck sh step4.sh > step4.txt   # trace_id で 1 行・1 人分を消す（PG の表から 3 人分が消える）
docker compose exec -T duck sh -c 'psql -h pg -U postgres -d logs -c "CREATE DATABASE sns" && psql -h pg -U postgres -d sns -f step5-seed.sql'   # SNS の形の users・posts・likes（3 分半）
docker compose exec -T duck sh step5.sh > step5.txt   # 書き出しと集計 2 本
sh step5-load.sh > step5-load.txt                     # 集計を繰り返す間の pgbench（Mac から。PG の箱の pgbench を使う）
docker update --cpuset-cpus 0-5 day086-pg-1; docker update --cpuset-cpus 6-7 day086-duck-1; sh step5-load.sh   # CPU を分けた時（step5-load-split.txt）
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

## ステップ3: 読む量を減らす仕組み

[step3.sh](step3.sh) で、1 時間分（59,524 行、全体の 1/168）の件数と平均を測った（[step3.txt](step3.txt)・[step3-cluster.txt](step3-cluster.txt)、11 回の真ん中）。

| 置き方 | 真ん中 | 読んだ量 | 用意に払ったもの |
|---|---|---|---|
| DuckDB × 時刻順の Parquet | 5.0 ms | 行グループ 2 / 84 | 時刻順に書く |
| DuckDB × ばらばらの Parquet | 38 ms | 82 / 82 | — |
| PG 索引なし | 261 ms | 207,000 ページ | — |
| PG B-tree | 5.5 ms | 1,428 ページ | 索引 214MB・2.6 秒 |
| PG BRIN（COPY のまま） | 24.6 ms | 7,168 ページ | 索引 72kB・0.6 秒 |
| PG BRIN（CLUSTER の後） | 11.1 ms | 1,408 ページ | 並べ直し 16.8 秒 |

時刻順の Parquet で返す列を変えると、`count(*)`・`count(trace_id)` は 4ms、全 12 列は 26ms（PG の B-tree より遅い）。

- 行の形の不利は、読む行が多い時だけ。B-tree で 6 万行に絞ると、ほぼ時刻順の表の約 1,200 ページ（11MB）が全部 shared_buffers に当たり、全列を読んでも数 ms。代わりに索引 214MB と、書くたびの索引の更新を払う。全列を返すと、列の形は行に組み立て直す分だけ遅い
- min/max で飛ばすのは並んでいる時だけ。ばらばらにすると 82 個の行グループがどれも全期間にまたがる。並び順は書く側が `COPY ... ORDER BY` で決める
- PG の表は、時刻順の CSV（前の行より古い行 0）から COPY しても、ページの中では少し崩れた。相関は 0.99998 だが、1 時間分が 128 ページの範囲 15 個に散り、範囲ごとの min/max が 16〜25 分ずつ重なるので、BRIN は 7,168 ページを読んだ。CLUSTER の後は 1,408 ページ。BRIN は Parquet の min/max と同じ考え方だが、PG ではページの中の並びを書き手が決められない

## ステップ4: 1 行を引く・1 人分を消す

[step4.sh](step4.sh) で、行の形が得意な仕事を両方にやらせた（[step4.txt](step4.txt)）。

trace_id で 1 行:

| 置き方 | 真ん中 | 用意に払ったもの |
|---|---|---|
| DuckDB × Parquet | 119 ms | — |
| DuckDB × 自前のファイル | 59 ms | — |
| PG 索引なし | 3,224 ms | — |
| PG B-tree | 0.1 ms（5 ページ） | 索引 563MB・18.6 秒 |

1 人分（約 1,000 行、3 人）を消す:

| 置き方 | 時間 | ほかに |
|---|---|---|
| PG `DELETE`（索引なし） | 1.2〜1.8 秒 | WAL 約 8MB。表は 1.6GB のまま |
| Parquet をその人なしで書き直す | 14.9〜22.5 秒 | 437MB を丸ごと |
| DuckDB の自前のファイルで `DELETE` | 0.3〜1.0 秒 | CHECKPOINT の後も 449MB のまま |

- trace_id はランダムなので Parquet の min/max で飛ばせず、列の 184MB を全部読む（DuckDB 2.0.1 はブルームフィルターを辞書の列にしか書かず、trace_id は PLAIN）。PG は B-tree で 5 ページ（40KB）。約 1,000 倍の差は、読む量の差（4,000 倍以上）による
- その代わり、trace_id の B-tree は 563MB で、表の 1/3、Parquet 全体より大きい。ランダムな 32 文字は縮まない
- Parquet は不変なので、1,000 行のために全部を読み、展開し、絞り、圧縮し直す。DuckDB の表から書く時（6.4 秒）より遅い
- PG の WAL が 1,000 行で約 8MB なのは、チェックポイントの後で初めて変えるページを丸ごと書くから（full_page_writes）。PG の DELETE も DuckDB の DELETE も印を付けるだけで、場所はすぐには戻らない

## ステップ5: SNS の DB を DuckDB から読む

[step5-seed.sql](step5-seed.sql) で、SNS と同じ形の users・posts・likes を別の DB に作った（1 万人・投稿 100 万件・いいね 5,124,372 件、1.37GB）。[step5.sh](step5.sh) で、日ごとの投稿数といいね上位 10 の 2 本を測った（[step5.txt](step5.txt)、5 回の真ん中）。上位は PG と DuckDB で同じ。

| やり方 | 時間 | 用意 |
|---|---|---|
| PG で直接 | 1,995 ms | — |
| DuckDB × ATTACH（postgres 拡張） | 1,991 ms | ATTACH |
| DuckDB × 書き出した Parquet | 109 ms | 書き出し 1.5 秒。posts 31MB・likes 65MB（PG は索引込みで 279MB・1,025MB） |

[step5-load.sh](step5-load.sh) で、集計を 26 秒繰り返す間に pgbench（4 接続）で「1 人の投稿 20 件」を流した（[step5-load.txt](step5-load.txt)・[step5-load-split.txt](step5-load-split.txt)、ms）。

| 集計 | 8 CPU を分け合う: 回数 | tps | p95 | CPU を分けた時: 回数 | tps | p95 |
|---|---|---|---|---|---|---|
| なし | — | 15,634 | 0.33 | — | 13,773 | 0.41 |
| PG で直接 | 13 | 12,697 | 0.63 | 3 | 11,664 | 0.61 |
| DuckDB × ATTACH | 12 | 12,267 | 0.65 | 12 | 12,409 | 0.60 |
| DuckDB × Parquet | 141 | 8,825 | 1.04 | 99 | 11,689 | 0.64 |

- ATTACH は要る列だけを PG に頼み、PG は COPY の binary 形式でページの範囲ごとに並列に流す。送る手間と DuckDB の集計の速さが相殺して、PG で直接と同じ。得は「今の値を SQL 1 つで」の手軽さ
- 利用者に一番響いたのは、PG に触らない Parquet。1 回 0.1 秒なので 26 秒で 141 回まわり、8 CPU を使い切って、同じ VM の PG と取り合う。CPU を分けると、ほかの 2 つと並ぶ。PG の外で集計する得は、別の CPU で動かして初めて出る
- pgbench は Debian の postgresql-client に入っていない（ラッパーが「postgresql-client-<版> を入れて」と止まる）ので、PG の箱（Alpine）のものを使った

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 列の形でどれだけ縮むか | NDJSON の 1/6.4。64% はランダムな ID で、16 進は zstd で約 1/2 まで |
| 行の形（PG）の大きさ | NDJSON の 0.60。項目名より行の見出しのほうが小さい |
| 集計はどれだけ速いか | 27〜49 倍。PG は表の 74% のページを毎回外から読む |
| 変換せずに NDJSON・CSV を読むのは使えるか | 0.6〜2.8 秒。Parquet の 6 秒は集計 2〜3 回で元が取れる |
| min/max で飛ばすのに並び順がどれだけ効くか | 時刻順 5ms・ばらばら 38ms。PG の BRIN も同じ考え方だが、COPY の後のページの並びに左右される |
| 1 件の操作はどれだけ遅いか | 1 行は約 1,000 倍、1 人分を消すのは約 10 倍、PG が速い |
| SNS の DB を DuckDB から読む 2 つの道 | ATTACH は PG で直接と同じ速さ。書き出しは 1.5 秒で、集計は 18 倍速い |
| 集計が利用者に響くか | 同じ CPU では Parquet が一番響く（p95 0.33→1.04ms）。CPU を分けると 3 つとも約 0.6ms |

## 後片付け

`docker compose down -v --rmi local` でコンテナ・ボリューム（ログ・Parquet・PG のデータ、計 7GB ほど）・イメージを消した。記録としてスクリプトと結果の .txt だけを残す。
