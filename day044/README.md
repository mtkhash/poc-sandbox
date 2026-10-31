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
go run ./step2 -watch 90s            # 10区間に分けて窓口が散らばるかを見る
go run ./step2 -scatter -watch 20s   # SCATTER で散らしてから n1 で読む
go run ./step2 -mode grow            # 区間の上限 64 MiB で約 256 MB を入れる
go run ./step3                       # 書き続けながら n1 を docker kill し、30秒後に戻す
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

## ステップ2: 区間（range）と窓口（leaseholder）

[step2/main.go](step2/main.go): 1万行の表を `SPLIT AT` で10区間に分け、窓口の台を5秒ごとに見た。次に `SCATTER` で散らし、n1 から各区間を 200 回ずつ読んだ（3回）。最後に区間の上限を 64 MiB にして、1KB の行を約 256 MB 入れた。

| 試したこと | 予想 | 結果 |
|---|---|---|
| 10区間に分けた後の窓口 | 1分以内に 3・3・4 くらい | 分ける前の窓口（n3）を10区間とも引き継ぎ、90秒で動いたのは1区間 |
| `SCATTER` した後の窓口 | — | すぐ 2・4・4、2・3・5、4・2・4 に |
| n1 から読む・n1 が窓口の区間 | 0.3 ms | 0.30〜0.34 ms |
| n1 から読む・ほかの台が窓口の区間 | 0.45 ms | 0.46〜0.47 ms |
| 上限 64 MiB で 256 MB 入れる | 区間が自動で増える | 208 MB まで1区間のまま、その後 5 → 7 → 8 区間（各 34〜45 MB）。窓口は8区間とも n3 |

- 区間の上限は 64 MiB より小さくできない（`RangeMaxBytes 1048576 less than minimum allowed 67108864`）
- 窓口は表ごとでなく、クラスタ全体の窓口の数（n1=22・n2=19・n3=28、`cockroach node status --ranges`）と負荷で動かす。負荷のない表が1台に偏っていても、急いで直さない
- 分けるのは書き込みの後から追いかける。10秒で 200 MB 入れると、その間は上限を超えた1区間のままだった

## ステップ3: 書き続けながら1台を落とす

[step3/main.go](step3/main.go): 10区間に分け、窓口を `ALTER RANGE ... RELOCATE LEASE` で n1 に4つ・n2 と n3 に3つずつ置いた。区間ごとに1接続（すべて n2 につなぐ）で INSERT し続け、n1 を `docker kill`、30秒後に `docker start`。4回（1回目は `SCATTER` で散らし、n1 の窓口は2区間）。

| | 予想 | 結果 | 参考: day43 の Patroni |
|---|---|---|---|
| n1 が窓口だった区間（計14区間）の、書けない時間 | 3〜9 秒 | 3.6〜5.8 秒。窓口は n2 か n3 へ | 全体が 22〜27 秒 |
| ほかの区間（計26区間） | 止まらない | 最長 0.08〜0.16 秒 | 同上 |
| 消えた件数 | 0 | 0 | 0（同期） |
| エラー | — | 止まった区間ごとに 1件、`40003`（結果が分からない）。その id が表にあったのは 14件中 7件 | 切断のエラー。表にあるかは区別がつかない |
| n1 を戻した後の30秒 | 窓口が戻る | 戻らなかった（n1 の窓口は 0 のまま） | 戻った台は standby |

- 止まるのは、落ちた台が窓口だった区間だけ。ほかの区間は、窓口と残りの1台で過半数（2/3）が取れるので止まらない
- `SCATTER` の直後に n1 を戻した2回は、n1 に窓口が1つも置かれず、落としても何も止まらなかった。どこが止まるかは、窓口がどこにあるかで決まる
- `40003`（statement_completion_unknown）は、書けたか分からないことを DB が明示するエラー。day43 の幽霊と同じで、書き手はやり直しても重複しないようにする
