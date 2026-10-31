# day44: 分散 DB（CockroachDB）

## ステータス

進行中

CockroachDB v26.3.4 を手元で3台動かし、書く速さ・データの分け方・台が落ちた時の動きを、day43 の PostgreSQL（同期のレプリケーションと Patroni）と比べる。使い捨ての実験なので `day044/` の中に置く。

## 進め方

1=書く速さを PostgreSQL と比べる、2=区間（range）と窓口（leaseholder）を見る、3=書き続けながら1台を落とす、4=2台を落とす、5=まとめ。

```sh
docker compose up -d   # n1〜n3（:26251〜26253、管理画面 :8090）・single（:26260）・PostgreSQL 17（:5446）
docker compose exec n1 cockroach init --insecure --host=n1
docker compose exec n1 cockroach sql --insecure --host=n1 -e "CREATE DATABASE lab"
docker compose exec single cockroach sql --insecure -e "CREATE DATABASE lab"
go run ./step1
```

ライセンスキーなしで起動し、ログにライセンスの警告は出なかった。

## ステップ1: 書く速さを PostgreSQL と比べる

[step1/main.go](step1/main.go): 1接続で autocommit の INSERT・主キーの SELECT を1,000回ずつ。3回の範囲。

| | INSERT 1件（予想） | SELECT 1件 | `SELECT 1` |
|---|---|---|---|
| PostgreSQL 1台 | 0.26〜0.28 ms | 0.15 ms | 0.13〜0.15 ms |
| 参考: day43 の PostgreSQL・同期 | 0.52 ms | — | — |
| CockroachDB 1台 | 0.79〜0.84 ms（1.5） | 0.30〜0.35 ms | 0.25 ms |
| CockroachDB 3台（n1 につなぐ） | 1.48〜1.57 ms（2.5） | 0.46〜0.48 ms | 0.25 ms |
| CockroachDB 3台（表の窓口の n2 に直接） | 1.49〜1.53 ms | 0.31 ms | 0.25 ms |

- 1台でも PostgreSQL の約3倍。`SELECT 1` も約2倍で、SQL を受けて返すだけの部分から重い
- 3台にすると書き込みは +0.7 ms。窓口に直接つないでも変わらないので、台の間の中継ではなく、複製（2台が受け取るまで待つ）の分。day43 の PostgreSQL の同期（+0.2 ms）より大きい
- 読み取りは複製を待たず、窓口が1台で返す。窓口でない台につなぐと、窓口へ中継するぶん +0.15 ms
