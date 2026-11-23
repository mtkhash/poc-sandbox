# day63: 接続プールとキャンセル

## ステータス

完了

アプリが DB への接続をどう作り置いて使い回すか（Go の `database/sql`・PHP-FPM・Puma・PgBouncer）と、足りない時・多すぎる時・止めたい時に何が起きるかを、PostgreSQL 17（`max_connections=100`）と MySQL 9.7 で確かめる。使い捨ての実験なので `day063/` の中に置く。確かめ役は Go の [probe/](probe/)（pgx v5 の stdlib・go-sql-driver/mysql）。

## まとめ

```
DB の接続の数 = プロセスの数 × 1プロセスのプールの本数
足りない → アプリの中（プール・FPM・Puma の列）で待つ。DB からは見えない
多すぎる → DB に断られる（53300 too many clients already）
間に PgBouncer → 少ない本物の接続を取引ごとに貸し回す。接続にくっついた状態（作り置きの文・SET）が壊れる
```

| 見るもの | 結果 |
|---|---|
| `database/sql` の既定（取っておくのは2本） | 50本の同時を10回で接続を482回作り、1回が 28〜82ms（`SetMaxIdleConns(50)` なら 11ms） |
| プールの上限 10・同時100本の50ms | p50 約310ms。DB で動くのは10本だけ |
| 上限なし・同時150本 | 51本が `53300` |
| PHP-FPM（ワーカー10）・Puma（2×5） | どれも DB の接続は10本。PDO の既定は毎回つなぎ直して1〜2割遅い |
| PgBouncer（transaction・10本） | 同時500本が全部通る。作り置きは `max_prepared_statements` が要り、`SET` はほかの人に漏れる |
| 200ms の期限 | pgx は DB でも止まる（約210ms）。go-sql-driver と、`r.Context()` を渡さない HTTP は DB で5秒走る |

覚えておくこと: `SetMaxIdleConns` は `SetMaxOpenConns` と同じ値にする。台数やプロセスを増やす時は、接続の数の掛け算を `max_connections` と比べる。PgBouncer の transaction モードでは、取引の外で `SET` しない。問い合わせには `r.Context()` を渡す。

## 進め方

1=準備と `database/sql` の既定、2=プールが足りない時と DB の上限、3=PHP-FPM・Puma の接続の持ち方、4=PgBouncer、5=キャンセル、6=まとめ。

```bash
docker compose up -d --wait   # pg と mysql。step3 は --profile apps、step4 は --profile pgb
./step1.sh                    # ほか step2〜5.sh。probe は CGO_ENABLED=0 GOOS=linux go build -o probe-linux して、pg の名前空間で動かす
```

## ステップ1: `database/sql` の既定

50本の goroutine で `select pg_sleep(0.01)` を同時に投げ、10回くり返した。作った接続は `pg_stat_database.sessions` の差（3回とも同じ値）。

| 設定 | 作った接続 | `MaxIdleClosed` | 1回の時間 |
|---|---|---|---|
| 既定（上限なし・取っておくのは2本） | 482（50 ＋ 48×9） | 480 | 28〜82ms |
| `SetMaxIdleConns(50)` | 50 | 0 | 1回目 56〜70ms、2回目から 11〜15ms |

50本を同時に作ると、PostgreSQL が50回 fork して8つの CPU を取り合うので、1本ずつ作った時（day61 の 1.1ms）よりずっと重い。

## ステップ2: プールが足りない時と DB の上限

`select pg_sleep(0.05)`、3回の範囲。

| 試したこと | 結果 |
|---|---|
| 上限10・同時100本 | 全体 514〜522ms、p50 308〜316ms・最大 514〜520ms、`WaitCount` 90。DB で同時に動いたのは10本 |
| 同じで各200ms の期限 | 成功30、プールで待ったまま諦め 59〜60（`context deadline exceeded`。DB に届いていない）、走っている最中に切られ10（`timeout: …`）、`bad connection` 0〜1 |
| 上限なし・同時150本 | 99本が通り、51本が `FATAL: sorry, too many clients already (SQLSTATE 53300)` |

通ったのが99本なのは、測るための接続1本を引いた数。`app` は superuser なので、予約の3本（`superuser_reserved_connections`）も使えている。

## ステップ3: PHP-FPM・Puma の接続の持ち方

nginx ＋ PHP-FPM（`pm=static`・`pm.max_children=10`、[php/](php/)）と Puma（2プロセス × 5スレッド、`connection_pool` で5本、[puma/](puma/)）に、`select pg_sleep(0.05)` のページを置き、同時50本で200リクエスト。persistent と Puma の接続は負荷の後も開いたまま残り、次の計測に混ざったので、計測ごとに起こし直した（3回の範囲）。

| 作り | 作った接続 | 同時に開いた | 終わった後に開いている | 時間 |
|---|---|---|---|---|
| PHP-FPM、PDO の既定 | 200 | 10 | 0 | 1.20〜1.32秒 |
| PHP-FPM、`PDO::ATTR_PERSISTENT` | 10 | 10 | 10 | 1.08〜1.09秒 |
| Puma | 10 | 10 | 10 | 1.10〜1.14秒 |

PHP の既定は php のコンテナから `host=pg`（SCRAM の通り道）へ10本同時につなぎ直すので、20回で 0.1〜0.2秒遅れる。サーバーを4台にしてそれぞれワーカーを50にすると、200本で `max_connections` を超える。

## ステップ4: PgBouncer

PgBouncer 1.26.1、`pool_mode=transaction`・`default_pool_size=10`。`max_prepared_statements` が 0 と 200 の2つを立てた（[pgbouncer/](pgbouncer/)）。3回の範囲。

| 試したこと | 結果 |
|---|---|
| 上限なしの Go から同時500本、直に | 400〜411本が `53300` |
| 同じで PgBouncer 経由 | 全部通る。DB の接続は10本、2.67〜2.70秒 |
| pgx の作り置き（同時50本 × 20回）、`max_prepared_statements=0` | `prepared statement "stmtcache_…" already exists (42P05)`。1回目 851/1000、2回目から 1000/1000 |
| 同じで `max_prepared_statements=200` | 失敗0 |
| A が取引の外で `SET statement_timeout = '10ms'` の後、B が同時50本 | 14〜15本が `57014 canceling statement due to statement timeout` |

- pgx の作り置きの名前は SQL のハッシュなので、どのクライアントが作っても同じ名前になり、ほかの人が作り置いた本物の接続に当たると「もうある」で落ちる。本物の接続は残るので、2回目からは10本全部に古い文が残っていた
- 漏れた接続は10msで打ち切るぶん早く空き、ほかより多く貸される。被害は「10分の1」（約5本）より大きい。`SET LOCAL` か、接続の時の設定（DSN）にする

## ステップ5: キャンセル

`select pg_sleep(5)`（MySQL は `select sleep(5)`）に200msの期限（3回とも同じ傾向）。

| 試したこと | Go に返る | DB で消えるまで |
|---|---|---|
| pgx | 202〜205ms（`timeout: context deadline exceeded`） | 210〜220ms |
| go-sql-driver | 200〜201ms | 5.00〜5.01秒 |
| HTTP の客が200msで切る、ハンドラーが `r.Context()` を渡す | ― | 210〜220ms |
| 同じで、`db.Exec`（Context なし） | ― | 5.01〜5.02秒 |

- pgx 5.13 の既定（`DeadlineContextWatcherHandler`）は、期限が来ると接続に期限を切って待つのをやめ、使えなくなった接続を捨てる時（`asyncClose`）に CancelRequest を送る。DB のログは `canceling statement due to user request` の後に `Connection reset by peer`。キャンセルのたびにプールの接続が1本減り、つなぎ直しになる
- go-sql-driver は接続を閉じるだけで `KILL QUERY` を送らない。止めるなら別の接続から `KILL QUERY`、DB 側の `max_execution_time`（SELECT だけ）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| `database/sql` の既定で困ることはあるか | 取っておくのが2本なので、同時に多く使うと毎回つなぎ直し、3〜7倍遅い |
| プールが足りない時はどう見えるか | アプリの中で待ち、50msが300msになる。DB からは10本しか見えない |
| DB の上限を超えるとどうなるか | `53300 too many clients already` で断られる |
| PHP-FPM・Puma は接続をどう持つか | プロセス（ワーカー）× プールの本数。persistent と Puma は負荷の後も開いたまま |
| PgBouncer で何が良くなり、何が壊れるか | 500本を10本でさばける。作り置きの文は `max_prepared_statements` で直り、`SET` は漏れる |
| `context` で問い合わせは止まるか | pgx は DB まで止まる。go-sql-driver と Context を渡さないハンドラーは DB で走り続ける |

## 後片付け

`docker compose --profile apps --profile pgb down -v --rmi local` でコンテナ・ボリューム・作ったイメージ（php・puma）を消した。ステップ4 の途中で Docker の VM のディスク（58GB）が一杯になって pg が止まったので、`docker builder prune -af` と `docker image prune -af` で約40GB空けた（過去の day のイメージは、次に使う時に pull かビルドし直しになる）。バイナリは `.gitignore` で残さない。
