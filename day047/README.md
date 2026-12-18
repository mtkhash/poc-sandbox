# day47 2相コミットと分散ロック

DB が1つという前提（day11 の advisory lock、1つのトランザクション）が、DB が2つになると崩れる。PostgreSQL 2台の `PREPARE TRANSACTION` で 2相コミット（2PC）を組み、調整役が落ちた時を day42 の outbox と補償（Saga）で比べる。多重起動の防止を Redis と etcd のロックで組み、ロックの期限切れとフェンシングトークンを確かめる。使い捨ての実験なので `day047/` の中に置く。

## ステータス

完了

## まとめ

```
2PC         : 参加者は準備の後は自分で決めない。調整役の決定の記録がないと片付けられない
outbox・Saga : ロックは残さない代わりに、relay の間隔のあいだ途中の状態が見える
分散ロック   : 置き場は期限しか見ない。止まった持ち主の書き込みは、書き込み先が番号で断る
```

| | 何が壊れたか | 誰が判断するか | 防ぎ方 | 代わりに払うもの |
|---|---|---|---|---|
| 2PC | 調整役が PREPARE の後に落ちると、行のロックが再起動後も残る。片方だけ確定すると合計 999 | 調整役（決定の記録） | 確定の前に決定を fsync し、片付けの道具が読む | 1台の 0.6ms に対し 1.0〜1.7ms。宙ぶらりんの間は書き手が待つ |
| outbox ＋ Saga | 落ちても止まらないが、送り直しで二重の入金 | 受け手（inbox）・relay | 受け手で重複を除く。断られたら返金を業務として書く | 約 100ms のあいだ合計が合わない |
| Redis のロック | 期限切れの後に止まっていた持ち主が書く。素直な `DEL` は人のロックを消す | ロックの置き場（期限だけ） | 消すのは Lua で自分の時だけ | 二重の書き込みは防げない |
| フェンシングトークン | 書く時だけ確かめると、新しい持ち主がまだ書いていない間は古い番号が通る | 書き込み先（PostgreSQL） | 取った直後に番号を書き込み先へ知らせる | 確認の手間は測れる差にならなかった |

etcd にしても lease の期限切れは防げず、1台構成では Redis と結果が同じだった。etcd の強み（過半数に書くので置き場が落ちても番号が巻き戻らない）は確かめていない。

## 進め方

1=準備、2=2相コミットを組む、3=調整役が落ちた時（outbox・Saga と比べる）、4=Redis のロックと期限切れ、5=フェンシングトークン（etcd）、6=まとめ

```sh
docker compose up -d   # pg1:55431・pg2:55432・redis:56379・etcd:52379
```

## ステップ1 準備

[compose.yaml](compose.yaml) で、PostgreSQL 17 の2台、Redis 8.0.6、etcd 3.6.5 を立てた。

- `max_prepared_transactions` の既定は 0。この状態では BEGIN と INSERT は通り、`PREPARE TRANSACTION` の時点で `ERROR: prepared transactions are disabled` になって、トランザクションは取り消された（行は 0）
- 10 にした pg2 では PREPARE が通った。psql を抜けても `pg_prepared_xacts` に残り、確定前なので行は見えなかった
- 設定の種類は `postmaster` で、起動時にしか変えられない。`ALTER SYSTEM` と `pg_reload_conf()` の後は `pending_restart = t` になり、再起動で効いた。再現しやすいように compose の `command` で渡す形にした
- メモリは pg1 19MB・pg2 42MB・Redis 12MB・etcd 12MB で、合計約 85MB

## ステップ2 2相コミットを組む

[step2/main.go](step2/main.go)。A の口座は pg1、B の口座は pg2。1台の比較用に pg1 に B1 も置き、1円の送金を 1000 回ずつ実行した（`go run ./step2 setup && go run ./step2 bench`）。2PC は、各台に `BEGIN → UPDATE → PREPARE TRANSACTION 'gid'` を送り、両方の準備が済んだら `COMMIT PREPARED 'gid'` を送る。

| 方式 | 往復 | 中央値（3回） | 1台との比 |
|---|---|---|---|
| ① 1台の COMMIT | 4 | 0.56〜0.66 ms | 1 |
| ② 2PC を順に | 8 | 1.32〜1.71 ms | 約 2.6 倍 |
| ③ 2PC を2台に並べて | 1本の道筋で 4 | 0.98〜1.05 ms | 約 1.7 倍 |

- 1往復（`SELECT 1`）は 144µs で、fsync は 1回 84µs（`pg_test_fsync`。Docker Desktop の VM のディスク）。時間のほとんどは往復の回数で決まり、① は 4 往復 ≒ 0.58 ms とほぼ同じ。`synchronous_commit=off` でも ① は 0.56 ms で変わらなかった
- ③ でも 1台より遅いのは、PREPARE と COMMIT PREPARED の2段を待つ間に、2台のうち遅い方を待つため
- 3,000 回の後も合計は 1,000,000 のまま、`pg_prepared_xacts` の残りは 0

## ステップ3 調整役が落ちた時

[step3/main.go](step3/main.go)。A（1000）から B に 1 送る。2PC は2か所で調整役を `os.Exit` させ、同じ送金を outbox ＋補償（Saga）でも組んだ（`go build -o step3/s3 ./step3`、`s3 reset; s3 -crash X 2pc; s3 probe`）。

| 場面 | 残るもの | A の行の UPDATE | 合計 |
|---|---|---|---|
| X: 2台の PREPARE の後 | pg1・pg2 に準備済み。pg1・pg2 を再起動しても残った | `lock_timeout` 3秒で失敗。SELECT は 0.2ms で古い残高を読んだ | 1000 |
| Y: pg1 の COMMIT PREPARED の後 | pg2 だけに準備済み | 通った | **999**（片付けるまで） |
| outbox: pg1 の COMMIT の後 | outbox の未送信1行。ロックなし | 通った | 999（relay まで） |
| relay: 入金の後・送った印の前 | 次の relay が同じ入金を送り、inbox で重複として除いた | 通った | 1000 |

- 準備済みのトランザクションは、`pg_locks` に pid のない行（`RowExclusiveLock` と `transactionid` の `ExclusiveLock`）として残る。持ち主の接続がないので、`pg_terminate_backend` でも外せない
- 参加者の一覧（`pg_prepared_xacts`）からは、ほかの台が確定したか取り消したかが分からない。Y では pg1 の gid は確定で消えており、取り消しで消えた時と区別がつかない。調整役が、COMMIT PREPARED を送る前に決定をファイルに書いて fsync しておき、片付けの道具がそれを読んで、記録があれば COMMIT PREPARED、なければ ROLLBACK PREPARED を送る形にした。X は取り消し、Y は確定で合計 1000 に戻った
- Saga: B の口座を凍結して入金を断らせ、relay が A に返金した。2ms ごとに合計を読む読み手は、3回とも約 **100〜115ms** の間（35〜38 回）合計が 999 を見た。凍結なしの成功でも同じ約 100ms で、合わない時間は補償の有無ではなく relay の間隔（100ms）で決まった

| | 2PC | outbox ＋ Saga |
|---|---|---|
| 調整役が落ちた時 | 行のロックが残り、書き手が待つ。決定の記録がないと片付けられない | ロックは残らない。relay が送り直し、受け手が重複を除く |
| 途中の状態 | 確定までは見えない（Y の片付けの前を除く） | relay の間隔のあいだ、合計の合わない状態が読み手に見える |
| 取り消し | ROLLBACK PREPARED で何もなかったことになる | 逆の操作（返金）を業務として書く |

## ステップ4 Redis のロックと期限切れ

[step4/main.go](step4/main.go)・[step4/run.sh](step4/run.sh)。`SET lock:job <ID> NX PX 2000` で取り、取れなければ 100ms ごとに試す。仕事は pg1 の `jobs` に1行足すこと。w1 は取った直後に自分へ SIGSTOP を送り（GC の長い停止の代わり）、4秒後に外から SIGCONT で起こす。w2（期限 5秒・仕事 3秒）は 0.2秒後に、w3 は 4.2秒後に並ぶ。`jobs` には、書いた時点の Redis の持ち主が自分だったかも残した。

| 外し方・確かめ方 | 書いた順（持ち主でないのに書いた） |
|---|---|
| 素直な `DEL` | w1（×）→ w3 → w2（×） |
| 値が自分の ID の時だけ消す（Lua） | w1（×）→ w2 → w3 |
| 書く直前に `GET` で確かめる ＋ Lua | w1（×）→ w2 → w3 |

- w2 が取れたのは、w1 が止まった時ではなく期限の切れた 2.0〜2.1秒。Redis は期限だけを見ている
- w1 は 4.0秒に動き出し、持ち主が w2 になっているのに書いた。どの外し方でも防げなかった
- 素直な `DEL` では、w1 が w2 のロックを消し（消した数=1）、w3 が 4.5秒に入った。w2 の仕事中（2.1〜5.1秒）に w3 も動き、w2 は持ち主のない状態で書いた。Lua で消すと、w1 の DEL は 0 件で、w3 は w2 が外した 5.1秒まで待った
- `GET` で確かめた時は持ち主=自分だったが、その直後に止まったので、書いた時は w2 のものだった

## ステップ5 フェンシングトークン

[step5/main.go](step5/main.go)・[step5/run.sh](step5/run.sh)。ステップ4 と同じ場面（w1 は取った直後に4秒止まる）で、ロックを取るたびに増える番号を書き込みに添え、PostgreSQL が `UPDATE fence SET token = $1 WHERE name = 'job' AND token <= $1` と INSERT を1つのトランザクションで行い、0 行なら断る。

- etcd: 期限 2秒の lease を取り、`create_revision = 0`（鍵がまだない）の時だけ lease 付きで置く Txn。その revision を番号にした。Go のクライアントは使わず、HTTP の口（`/v3/lease/grant`・`/v3/kv/txn`・`/v3/lease/keepalive`・`/v3/lease/revoke`）を直に呼んだ。keepalive は期限の 1/3 ごとで、プロセスが止まると一緒に止まる
- Redis: `SET NX PX` と `INCR` を1本の Lua にし、取れた時だけ番号を返す

| 番号の出し方 | 確認 | 取った時に番号を知らせる | 書いた順（番号） |
|---|---|---|---|
| etcd | なし | — | w1(34) → w2(36) → w3(38) |
| etcd | あり | なし | w1(40) → w2(42) → w3(44) |
| Redis | あり | なし | w1(10) → w2(11) → w3(12) |
| etcd | あり | あり | w1 は断られた → w2(48) → w3(50) |
| Redis | あり | あり | w1 は断られた → w2(14) → w3(15) |

- 書く時だけ番号を確かめても、w1 は断られなかった。w1 が書いた 4.4秒には、w2 はまだ仕事中（書くのは 5.2秒）で、PostgreSQL は新しい番号をまだ見ていない。書き込み先が断れるのは、新しい番号を見た後だけ。新しい持ち主が、取った直後（仕事の前）に `fence` の番号を上げる形にすると、w1 は断られた
- 止まった w1 の lease も約 2秒で切れ、w2 が取れたのは etcd で 2.2〜2.3秒、Redis で 2.0〜2.1秒。etcd にしても期限切れ自体は防げない。動き出した w1 が lease を返そうとすると `requested lease not found` だった
- etcd の番号は 2 ずつ増えた。lease の切れや revoke で鍵が消えるのも1回の書き込みとして revision を進めるため
- 確認を足した書き込みの中央値（1000回 ×3）は、なし 423〜441µs・あり 412〜558µs で、差は測れなかった

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| `max_prepared_transactions=0` で PREPARE が通るか | PREPARE の時点でエラーになり取り消し。起動時にしか変えられない |
| 2PC は 1台の COMMIT の何倍か | 約 2.6倍・並べて約 1.7倍。fsync が速く、ほぼ往復の回数で決まった |
| 調整役が落ちると準備済みとロックが残るか | 残り、再起動しても消えない。pid のないロックで、外すのは COMMIT／ROLLBACK PREPARED だけ |
| outbox・Saga と比べて何が違うか | ロックは残らないが、補償の有無によらず relay の間隔ぶん途中が見える |
| Redis のロックで二重に動くか | 期限切れの後に w1 が書いた。Lua でも直前の GET でも防げない |
| フェンシングトークンで止まるか | 書く時だけの確認では止まらず、取った直後に番号を知らせると止まった |

## 後片付け

`docker compose down -v` でコンテナと中身を消した。ビルドした `step3/s3`・`step4/w`・`step5/w` と、調整役の決定の記録 `step3/decisions.log` は残さない（`.gitignore`）。
