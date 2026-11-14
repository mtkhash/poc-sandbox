# day58: SNS: PostgreSQL のレプリカ

## ステータス

完了

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day58/products/sns/)）の Compose にストリーミングレプリケーションの replica を足し、social の読み取りだけを向ける。投稿の直後に自分の投稿が見えない場面を再現し、対策を比べる（SNS の改善案「PostgreSQL のレプリカ」）。day43 の続き。

## まとめ

```
api（Go）──書く・書いた人の読み取り・ログインの確かめ──▶ db（primary）
   └──ほかの読み取り（落ちた・遅れた時は primary）────▶ db-replica（非同期）
```

| 分かったこと | 数字 |
|---|---|
| 書いた直後に Go の中で replica を読むと、ほぼ毎回ない | 投稿の応答のための読み直しで 200 回中 199 回が 500（行は書けている） |
| 同じマシンでは、HTTP を 1 回挟めば追いつく。遠い replica では毎回負ける | 遅らせないと 0%、100ms 遅らせると Go に直・画面とも 100% |
| 書いた人だけ primary に戻せば見える。LSN が sticky より得なのは、書いた後に間が空く人だけ | sticky・LSN とも 0%・primary で読んだ 26%。`remote_apply` は 0% だが POST 103ms |
| 同じマシンでは速くならない。primary の CPU は空く | RPS 2,343〜2,697 で同じ、db の CPU 233〜246% → 27〜30% |
| replica は落ちうる部品が増えるだけ。時間切れ・読み直し・遅れの見張りが要る | 直す前は 500 が 1,772・時間切れ 1,028、直した後はどれも 0 |

## 進め方

1=準備（replica・読み取り用の接続）、2=自分の投稿が見えない場面の再現と遅れ、3=対策を比べる（primary へ寄せる・sticky・LSN を待つ・`remote_apply`）、4=負荷をかけて読み取りを逃がす、5=replica が落ちた・大きく遅れた時、6=まとめ。

```sh
cd products/sns
docker compose exec -T db psql -U app -d sns < db/migrations/016_replication.sql   # 既にあるボリュームだけ（レプリケーション用のロール）
docker compose up -d db --wait                                  # hba_file を db/pg_hba.conf に替える
docker compose --profile replica up -d db-replica --wait        # 初回に pg_basebackup（スロット replica1）
DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns docker compose up -d --wait api
bash ../../day058/lab/step1.sh                                  # 種（day57）を入れ、タイムラインを primary・replica で2回ずつ
cd ../../day058/lab && ln -sfn ../../day056/lab/node_modules node_modules   # Playwright は day56 のを使う
bash step2.sh                    # replica の遅らせ方 0・100ms で、Go に直 500 回・画面 50 回 ×2（記録は out2/）
bash step3.sh                    # 100ms 遅らせ、primary・none・sticky・lsn・remote_apply（READ_AFTER_WRITE）
bash step4.sh                    # タイムラインの負荷 VU 50・100 を全部 primary・replica で
bash step5.sh after stop pause lag   # 10 秒目に壊して 15 秒後に戻す（READ_REPLICA_TIMEOUT・READ_REPLICA_BREAK・READ_MAX_LAG を 0 にすると直す前）
```

## ステップ1: 準備

- primary（`db`）: レプリケーション用のロール `sns_repl`（[016_replication.sql](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/db/migrations/016_replication.sql)）と、replica からの接続の許可（[db/pg_hba.conf](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/db/pg_hba.conf) を `hba_file` で読ませる。データの中の pg_hba.conf を書き換えないので、既にあるボリュームにも効く）
- replica（`db-replica`、profile `replica`、:5437）: 初回に `pg_basebackup -R -X stream -C -S replica1`、非同期。`REPLICA_ARGS` で設定を足せる
- Go: `DATABASE_URL_SOCIAL_READ` があれば、social の読み取り（`Get`・`Timeline`・`UserPosts`・`Visibility`・`Entries`・`LikeParts`）だけをその pool で読む（[pg/post.go](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/api/internal/social/internal/adapter/pg/post.go)）。書く前の確かめ（`Author`、`Like` の中の SELECT）と account は primary のまま。既定（空）は今までどおり

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| replica の作成（36 MB） | 数秒 | `up --wait` まで 3.4 秒 |
| 書いた後の `replay_lag` | 1ms 未満 | 0.45〜1.4ms（10 回） |
| replica への書き込み | 断られる | `cannot execute INSERT in a read-only transaction` |
| `sns_social` で繋げるか | 繋げる | 繋げる。列の権限も写り、`password_hash` は `permission denied` |
| タイムラインの p50・p99（Go に直、1 VU、2 回） | 今と同じ 2.3ms 前後 | primary 1.42〜1.45ms・3.3〜3.7ms、replica 1.40〜1.43ms・3.3〜3.8ms |

p50 は予想より低いが、2.3ms は day57 の索引（`likes_user`）の前の値で、primary と replica の差はない。replica へ向いていることは、2 秒の k6 の間に replica の `xact_commit` が約 1,800 増えたことで確かめた。

## ステップ2: 自分の投稿が見えない場面

[step2/main.go](lab/step2/main.go) は Go に直で `POST /posts` → すぐ `GET /timeline` の先頭が自分の投稿かを見る（見えなければ見えるまで読み直す）。[step2.mjs](lab/step2.mjs)（Playwright）は画面で投稿し、フォームが空に戻った時の画面の先頭を見る（`refresh()` の結果は同じ応答で当たる）。[step2.sh](lab/step2.sh) で replica の `recovery_min_apply_delay` を 0・100ms にし、Go 500 回・画面 50 回を 2 回ずつ。Claude の判定は切った（`ANTHROPIC_API_KEY=`）。

始める前に、ステップ1の振り分けの誤りが出た。`Create` は確定の直後に、応答のために `Get` で読み直していて、これが replica へ行き、**200 回中 199 回が 500**（`not found`）。行は書けているので、押し直すと投稿が2つになる。読み直しを primary にした（`getPost(ctx, p.Pool, …)`）。

| | 予想（見えない） | 結果（2 回） |
|---|---|---|
| Go の中、確定の直後に replica で読む（直す前） | — | 99.5%（199/200） |
| (a) Go に直、遅らせない | 30% | **0%**（0/500・0/500） |
| (b) 画面、遅らせない | 5% 未満 | 0%（0/50・0/50） |
| (c) Go に直、100ms 遅らせる | 100% | 100%。見えるまで p50 101ms・最大 114ms |
| (c) 画面、100ms 遅らせる | 100% | 100%（読み直すまで古いまま） |

`POST` p50 1.6〜1.75ms、POST の応答から次の GET の応答まで p50 1.64〜1.70ms、画面の投稿から作り直しまで p50 92〜99ms。

(a) が 0% なのは、確定から次の GET の SELECT までの間を 1ms と少なく見たため。間には、POST の残り（primary での読み直し・応答を仕様で確かめる `CHECK_RESPONSES`・書き出し）、ホストとの HTTP の往復、GET の JWT の確かめが入り、合わせて 1ms を超える。一方、replica で見えるまでは day43 の 0.3ms 前後で、ステップ1の `replay_lag`（0.45〜1.4ms）は replica からの返事の往復を含む値だった。同じマシンでは、HTTP を 1 回挟むだけで追いつき、挟まない Go の中ではほぼ毎回負ける。100ms 遅らせると、どの経路も毎回負けた。

## ステップ3: 対策を比べる

Go に [pg/reads.go](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/api/internal/social/internal/adapter/pg/reads.go) を足し、`READ_AFTER_WRITE` で切り替える。`sticky` は書いた時刻を、`lsn` は確定の後の `pg_current_wal_lsn()` を、利用者ごとに Go のメモリに覚える（書き込み = 投稿・いいね）。`lsn` は読む時に replica に `pg_last_wal_replay_lsn() >= 覚えた LSN` を聞き、まだなら primary、越えたら覚えを消す。`remote_apply` は primary に `synchronous_standby_names = 'replica1'`、`ALTER ROLE sns_social SET synchronous_commit = remote_apply`。

[step3.sh](lab/step3.sh): replica を 100ms 遅らせ、ほかの 50 人のタイムライン（[step3-readers.js](lab/step3-readers.js)、毎秒 200 回）を流しながら、書く人が 20ms ごとに「投稿 → タイムライン」を 500 回（`remote_apply` は 120ms ごとに 100 回）。primary・replica の割合は posts の表を読んだ回数（`seq_scan + idx_scan` の差）。

| 対策 | 見えない（予想） | POST p50（予想） | 書いた人の GET p50（予想） | primary で読んだ割合（予想） |
|---|---|---|---|---|
| ① 全部 primary | 0%（0%） | 2.08ms（1.7） | 1.74ms（1.7） | 100%（100%） |
| 何もしない | 100% | 2.20ms | 1.73ms | — |
| ② sticky 5 秒 | 0%（0%） | 2.14ms（1.7） | 1.94ms（1.7） | 26%（約 3 割） |
| ③ LSN | 0%（0%） | 2.24ms（1.8） | 1.99ms（1.9） | 26%（②くらい） |
| ④ `remote_apply` | 0%（0%） | **103ms**（100 超え） | 1.90ms（1.7） | 2.4%（0%） |

ほかの人の読み取りは、どれも p50 1.7〜2.0ms・失敗 0。何もしない時の primary の割合は、見えるまで読み直す回が replica を 12.8 万回読んだので比べない。

- ③が②と同じ 26% なのは、書く人が 20ms ごとに書き、replica は 100ms 遅れるので、覚えた LSN に一度も追いつかなかったため。③が②より良くなるのは、書いた後に replica の遅れより長く間が空く人だけ。代わりに、書くたびに primary へ 1 回（POST +0.1ms）、読むたびに replica へ 1 回（GET +0.05ms）聞く
- ④の 2.4% は、Create の応答のための読み直し（ステップ2で primary にした）。④はアプリが何も覚えずに済むが、書き込みのたびに replica が当てるまで待つ。replica が遠ければその分、止まれば書き込みが止まる
- 初めは xact_commit（取引の数）で割合を数えたが、何もしない時にも primary の取引が replica と同じくらいあった（53 秒で 45,547・44,277。[out3/result-xact.txt](lab/out3/result-xact.txt)）。ログインの確かめ（day32 のトークンの世代）が、リクエストごとに account のロールで primary を読むため。social の読み取りを全部逃がしても、primary の問い合わせは半分にしかならない

## ステップ4: 負荷をかけて読み取りを逃がす

[step4.sh](lab/step4.sh): day57 の step2.js（Go に直のタイムライン、閉じたモデル、VU ごとに別の人）を、全部 primary・replica（遅らせない）で、VU 50・100 を2回ずつ。CPU は `docker stats` の6回の平均（Docker の VM は 8 CPU）。

| | 予想 | 全部 primary | replica で読む |
|---|---|---|---|
| RPS（VU 50） | 同じ（±10%） | 2,452・2,552 | 2,697・2,505 |
| RPS（VU 100） | 同じ（±10%） | 2,343・2,581 | 2,554・2,622 |
| p50（VU 50・100） | 同じ | 16.4〜16.7ms・34.3〜36.3ms | 17.5〜18.3ms・35.8〜36.2ms |
| p99（VU 50・100） | 同じ | 64.8〜87.8ms・113〜141ms | 35.3〜47.5ms・76.4〜91.7ms |
| db の CPU | 約 120% | 233〜246% | **27〜30%** |
| db-replica の CPU | 約 250% | 1〜2% | 223〜232% |
| api の CPU | — | 97〜109% | 94〜102% |

RPS は 2 回の幅の中で重なり、同じマシンでは伸びなかった（失敗はどれも 0）。day57 の索引の後（VU 50 で 3,193）より低いのは、その後に足した物（同時のハッシュの札など）とデータの差で、今回の2つは同じ時に測った。

外れたのは primary の残り。ログインの確かめは問い合わせの数ではタイムラインと同じだけあるが、主キーで users を1行引くだけなので、CPU では 1/3 ではなく約 1/8 だった。合計（約 255%）は primary だけの時より 4〜10% 多い。p99 は replica の方が 2 回とも低かった。

## ステップ5: replica が落ちた・固まった・大きく遅れた時

[step5/main.go](lab/step5/main.go) はほかの 50 人のタイムラインを毎秒 200 回（返事を待たずに出す。1回の待ちは 10 秒まで）流し、2 秒ごとに load0001 が投稿して、フォローしている load0004 のタイムラインに出るまでを測る。[step5.sh](lab/step5.sh) で 10 秒目ごろに壊し、15 秒後に戻す: stop = `docker stop`、pause = `docker pause`、lag = replica で `ALTER SYSTEM SET recovery_min_apply_delay = '30s'` と `pg_reload_conf()`。

直した所（[pg/reads_health.go](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/api/internal/social/internal/adapter/pg/reads_health.go)）: replica での読み取りに上限（`READ_REPLICA_TIMEOUT` 200ms）を付け、超えた・つながらない時は primary で読み直し、5 秒は replica を使わない（`READ_REPLICA_BREAK`）。裏で 1 秒ごとに primary の LSN を記録し、replica がまだ当てていない一番古い記録からの時間が 1 秒（`READ_MAX_LAG`）を超えたら使わない。Postgres のエラーのうち SQL の誤りは読み直さないが、最初の版はこれで、止める最中の `57P01`（管理者の操作で接続を切った）・`57P03`（止まる途中）の 4 件を 500 にしたので、SQLSTATE が 08・53・57 と 40001 は読み直すようにした。

壊していた間（10〜25 秒）の、ほかの人の読み取り（3,000 回）:

| 壊し方 | 予想（直す前） | 直す前 | 予想（直した後） | 直した後 |
|---|---|---|---|---|
| stop | 全部 500、1回 数百 ms | 500 が 1,772・時間切れ 5、p50 1.7〜5.3 秒 | 失敗 0 | 失敗 0（2 回。最初の版は 500 が 4）、p99 4.7〜50.6ms |
| pause | 60 秒待って時間切れ 100% | 時間切れ 1,028、p50 4.2〜10 秒 | 失敗 0、p99 200ms 台 | 失敗 0、p99 228ms（10〜15 秒）・50ms（15〜20 秒） |
| lag 30 秒 | 失敗 0 | 失敗 0、p50 1.8〜1.9ms | 失敗 0 | 失敗 0、p50 1.9〜2.2ms |

ほかの人の投稿が届くまで（load0001 → load0004）: 直す前は stop・pause・lag のどれも 14.6〜14.7 秒（戻すまで出ない。stop・pause の間は読み取りが失敗し、測る回が止まった）、直した後は stop・pause 2〜4ms、lag は壊した直後の 1 回だけ 1,283ms で、その後は 2〜16ms。

- pause・lag の「直した後」は最初の版で測った（SQLSTATE の直しは、Postgres が返すエラーだけに効き、時間切れ・遅れには関わらない）
- stop の直す前は、20〜25 秒（replica を戻す前）に失敗が 0 になったが p50 4.6 秒で、戻した後に返った
- pause は返事が来ないので、直す前は 10 秒の上限まで待った。直した後は、最初の 1 回が 200ms 待って replica を外し、5 秒後に 1 回試してまた外し、その後は裏の遅れの見張り（replica に聞けない = 使わない）が外したままにした
- lag は失敗が出ないので、遅れを見張らないと気づけない。直した後は、見張りが 1 秒の遅れを見つけた時に外し（api のログ `lag=1s use_replica=false`）、戻した後の見張りで戻した（14 秒後）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 投稿の直後に自分の投稿が見えない場面の再現 | 同じマシンでは 0%。replica を 100ms 遅らせると 100%、見えるまで p50 101ms。Go の中の読み直しは 99.5% |
| 書いてから replica で見えるまでの遅れ | 0.3ms 前後（day43）。`replay_lag` は返事の往復を含み 0.45〜1.4ms |
| 対策の比較（書いた側へ・LSN・sticky） | どれも 0%。sticky・LSN は primary で読んだ割合 26%、LSN は POST +0.1ms・GET +0.05ms。`remote_apply` は POST に遅れの分（103ms）が乗る |
| 読み取りを逃がすと何が変わるか | 同じマシンでは RPS は同じ。primary の CPU は約 1/8 に |
| replica が落ちた・大きく遅れた時 | 直す前は全員のタイムラインが止まり、投稿が 14.6 秒届かなかった。直した後は失敗 0 |

## 後片付け

種の load0001〜load2000 を `DELETE FROM users WHERE name ~ '^load[0-9]{4}$'` で消した（users 493・posts 254 に戻った）。replica は止めたままだと primary のスロット `replica1` が WAL を消させないので、コンテナ・ボリューム `sns_db-replica-data`・スロット（`pg_drop_replication_slot('replica1')`）を消した。次に `--profile replica` で起こすと、初回の `pg_basebackup -C` で作り直す。`remote_apply` の設定（`synchronous_standby_names`、`sns_social` の `synchronous_commit`）は戻した。api は replica を読まない既定で起こし直した。ロール `sns_repl`・`db/pg_hba.conf`・Go の `READ_*` は残る（`DATABASE_URL_SOCIAL_READ` が空なら今までどおり）。
