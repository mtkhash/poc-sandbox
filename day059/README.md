# day59: SNS: 止めずに出す

## ステータス

完了

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day59/products/sns/)）を、利用者に失敗を見せずに出し直す。graceful shutdown、expand/contract のマイグレーション、CSP（SNS の改善案）と、アプリのロジックの外側（同じ上限を層ごとに・Cookie の属性・気にしなくてよかった部分。IDEAS.md）。

## まとめ

```
ブラウザ ─▶ edge(nginx) ─▶ web(Next.js) ─▶ lb(nginx) ─▶ api / api2(Go) ─▶ db
            受け身のチェック   SIGTERM: close        受け身のチェック   SIGTERM: readyz 503
            ・keep-alive 既定  ＋Connection: close   ・500 は振り直さない → Shutdown → SSE を閉じる
                              ＋SSE の中継を閉じる                     列の変更は expand → 入れ替え → contract
```

| 分かったこと | 数字 |
|---|---|
| Go は SIGTERM で何もせずに終わる。1台では、止まってから次が受けるまでの空白が残る | 0.2 秒で終了（143）。1台の restart で 104〜255 件 |
| 2台なら、nginx が冪等な要求（GET・PUT・DELETE）を振り直す。POST は振り直さない | 即死で POST 502 が 7・8 件 |
| Shutdown は、返さない要求（SSE）を閉じさせないと待ち続け、待つ間の台が LB から外れ続ける | 10 秒で SIGKILL（137）、1回は両台が外れて 1,106 件。閉じさせると 0 件・0.3〜0.5 秒 |
| Node の `server.close()` は使用中の接続を閉じない。nginx 1.29.7 から upstream の keep-alive が既定 | SSE なしでも毎回 10 秒で SIGKILL。`Connection: close` で 143 |
| 受け身のヘルスチェックは、入れ替えの時に1回 refused を受けた台を 10 秒外す。直に答えても戻らない | 待たずに2台目を止めると 112・117 件、11 秒待つと 0 件 |
| 列の名前を一度に変えると旧版が全部失敗する。expand/contract なら 0 | 2,276・2,329 件 → 0 件、写しは約 0.4 秒 |
| 一瞬の ALTER でも、長いトランザクションを待つ間に後ろの読み取りを全部止める | p99 9.2〜9.4 秒、`lock_timeout 1s` ＋ やり直しで 1.0〜1.1 秒 |
| Cache Components の殻には nonce が入らない。`strict-dynamic` では全ページの JS が止まる | 違反 11〜13。`'self'` ＋ 殻のハッシュ 10 件で 0、速さは同じ |
| 方針の変更は Report-Only で先に数える | 何も壊さずに違反 114 件 |
| 外の層ほど安く断れるが、理由を伝えられない。間の層が説明を落とす | edge は読む前に 413、web は 500、Go の 413 は BFF が決まり文句に |
| http の localhost の `Secure` の Cookie は、WebKit だけ受け取らない | Chromium・Firefox は受け取る（`__Host-` も同じ） |

## 進め方

1=今の止め方を測る、2=Go の graceful shutdown、3=web（Node）の止め方、4=expand/contract、5=CSP、6=ロジックの外側、7=まとめ。

```sh
cd day059/lab && ln -sfn ../../day057/lab/node_modules node_modules   # k6 の道具は day57 のもの
# 種は day057/lab/seed.sql。setup で 20 人がログインするので、ログインの回数の上限を上げて起こす
ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 docker compose --profile web up -d --wait api web edge
bash step1.sh single 1     # 10 秒目に restart api（1台）
ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 GO_API_URL=http://lb:8080 \
  docker compose --profile lb --profile web up -d --build --wait api api2 lb web
bash step1.sh lb 1         # 10 秒目に api、25 秒目に api2 を restart
python3 stats.py out1/*    # 集計（out1/result.txt）
bash run2.sh               # ステップ2: A〜D と1台の C を2回ずつ（step2.sh）
bash run3.sh; bash run3b.sh   # ステップ3（cookies3.mjs で 50 人の Cookie を先に作る）
bash step4.sh a-1 a; bash step4.sh b-1 b; bash step4lock.sh c-1 c   # ステップ4
bash step5.sh enforce-1 enforce; bash step5-load.sh                 # ステップ5
bash step6.sh default; node step6.mjs cookie cookie-default         # ステップ6
```

比べるために足した口（`LAB_SHUTDOWN`・`LAB_WEB_SHUTDOWN`・`LAB_POST_COLUMN`・`LAB_XSS`・`LAB_CSP`・`LAB_MAX_BODY`・`LAB_ACTION_BODY_LIMIT`・`LAB_COOKIE_PREFIX`・`LAB_EDGE_EXTRA`）は、ステップ7で外した。スクリプトをそのまま流すには、ステップ6のコミットに戻す。

## ステップ1: 今の止め方を測る

[step1.js](lab/step1.js)（k6、開いたモデル、30 秒）で、Go 側へ `GET /timeline` 180 RPS と `POST /posts` 20 RPS、画面（edge 経由の `GET /`）へ 20 RPS をかけた。Go 側の宛先は、1台なら api（:8101）、2台なら lb（:8103）。10 秒目に `docker compose restart api` を実行し、2台の時は 25 秒目に api2 も同じようにした（[step1.sh](lab/step1.sh)）。画面は殻を先に返す（Cache Components）ので、Go が落ちていても 200 になる。そのため、本文に投稿がない応答を失敗として数えた。

| 条件 | 失敗（総数 6,600） | 内訳 | 失敗の幅 | restart | ExitCode |
|---|---|---|---|---|---|
| 1台 ① | 244 | EOF 106・refused 123・画面 15 | 1.13s（画面 3.0s） | 1.01s | 143 |
| 1台 ② | 104 | EOF 63・refused 36・画面 5 | 0.48s | 0.70s | 143 |
| 2台 ①② | 0・0 | ― | ― | 0.70〜0.86s | 143 |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| 1台の失敗 | 150〜300 件、ほぼ ECONNREFUSED | 104・244 件。EOF が約半分 |
| 2台の失敗 | 0〜5 件の 502 | 0 件。lb が切られた GET を 4〜5 件振り直していた |
| stop にかかる時間 | 1 秒未満 | SIGTERM から終了まで 0.17〜0.28 秒 |

- **Go は SIGTERM で何もせずに終わる**: 終了コードは 143（128 + 15）で、ログには終わりの行が残らない。止まってから新しい Go が待ち受けを始めるまでが空白で、合わせて 0.5〜1.1 秒あった。この間の失敗は2種類で、出る時間が分かれた
  - refused: 古い Go が終わってから、新しいコンテナが起動するまで
  - EOF: SIGTERM の直後から、新しい Go が待ち受けを始めるまで（新しいコンテナが起動してから 0.13〜0.38 秒）。Docker Desktop のポートの中継が接続を受けてから閉じるため
- **画面では、壊れ方が利用者に見えない**: 状態は 200 のまま、中身がエラーの画面になった。web のログには `ECONNREFUSED` と `getaddrinfo ENOTFOUND api` が残った。止まっている間はコンテナの名前も引けない
- **2台なら、nginx が隣の台に振り直して失敗が 0 になった**: 処理中の要求を切られた時のエラーは `recv() failed (104: Connection reset by peer)` と `upstream prematurely closed connection` で、2回で 9 件あった。どれも GET だったので、送った後でも冪等として振り直された。切られた台は、既定の `max_fails=1`・`fail_timeout=10s` で 10 秒外れた。POST は 10% で、切られた瞬間に処理中のものがなかった。運がよかっただけで、POST が切られれば失敗になる

## ステップ2: Go の graceful shutdown

[shutdown.go](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/api/shutdown.go) は、SIGTERM を受けると次の順に止める。

1. `GET /readyz` を 503 にする
2. `SHUTDOWN_DRAIN`（既定 0）だけ待つ
3. `Shutdown`（`SHUTDOWN_TIMEOUT` 既定 25s）を呼び、処理中の要求が終わるのを待つ
4. `RegisterOnShutdown` で SSE を閉じさせる（`Hub.Close`。閉じた後に来た購読には、閉じた channel を返す）
5. `serve` から戻り、main の defer で pool と OTel を片付ける

Compose の `stop_grace_period` は 30s にした（`API_STOP_GRACE`）。比べるための口 `LAB_SHUTDOWN` は、`kill` で今までどおり、`plain` で SSE を閉じない。

測り方は [step2.sh](lab/step2.sh)。ステップ1の負荷に、次を足した。

- `LAB_SLOW_PATH=/posts LAB_SLOW=300ms`: 投稿と、いいねの PUT・DELETE が遅くなる
- [step2/main.go](lab/step2/main.go): lb 経由の SSE を 50 人分張る。切れたら `Last-Event-ID` を付けて張り直す。別の1人が、その 50 人の投稿にいいねを付けては外す
- `NOTICE_REDIS_URL`: 知らせを台をまたいで届ける

そのうえで、2台を 10 秒目と 25 秒目に順に restart し、各条件を2回測った（[out2/result.txt](lab/out2/result.txt)）。

| 条件 | 失敗 | restart（api / api2） | ExitCode | Go の待ち | SSE の張り直し（平均）・取りこぼし |
|---|---|---|---|---|---|
| A 即死 | POST 502 が 7・8 | 0.5〜0.7s | 143 | ― | 約 120ms・0 |
| B Shutdown だけ、猶予 10s | **1,106**・0 | 10.6s / 7.8s | **137** / 0 | api は SIGKILL | 約 110ms・0 |
| C SSE も閉じる | 0・0 | 0.76〜1.23s | 0 | 0.27〜0.54s | 120〜144ms・0 |
| D C ＋ drain 5s | 0・0 | 5.5〜5.9s | 0 | 5.0〜5.6s | 121〜456ms・0 |
| 1台で C | 255・183 | 0.96〜1.09s | 0 | 0.28s | 0.94〜1.3s・0 |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| A の失敗 | POST 502 約 12 件 | 7・8 件、POST だけ。PUT・DELETE・GET は振り直された |
| B | 失敗 0、stop 約 10s、137 | stop 10.0s で SIGKILL、137。1回は **1,106 件**が失敗 |
| C | 失敗 0、stop 約 0.3s、取りこぼし 0 | 失敗 0、Go の待ちは 0.27〜0.54s（遅い POST の分）、取りこぼし 0 |
| D | C と同じ | 失敗は同じ 0。restart が 5 秒延びただけ |
| 1台で C | ステップ1と同じくらい | 183・255 件（ステップ1は 104・244 件） |

- **A では POST だけが失敗した**: nginx は、送った後の要求を冪等なメソッドの時だけ隣の台で読み直す。GET に加えて PUT・DELETE（いいね）も振り直された。予想より少ないのは、SIGTERM の瞬間に処理中の POST が、20 RPS × 0.3s の計算より少なかったため
- **B は、待つだけでは逆に悪くなりうる**: SSE が返さないので、Shutdown は待ち続け、10 秒目に SIGKILL された（137）。その 10 秒間、待ち受けを閉じたまま、プロセスは生きていた。lb はつなぐたびに refused を受け、その台を `fail_timeout=10s` で外し続けた。B-1 では、そこへ api2 を止めたので両方の台が外れ、`no live upstreams` で 502 が 25,728 件、k6 の失敗が 1,106 件になった。B-2 は同じ設定で 0 件で、たまたま外れが延びなかった。api2 の側は、SSE のクライアントが計測の終わりに自分から閉じたので、0 で終わった
- **C は、長い接続に終わりを伝えれば速く止まる**: SSE は閉じられてから約 120〜200ms で隣の台に張り直した。day56 の `Last-Event-ID` の出し直しで、取りこぼしは 0 だった。終了コードも 0 になり、「止め始めました」「処理中を待ち終えました（took）」がログに残る
- **drain は、この構成では要らなかった**: lb（nginx OSS）は `/readyz` を見ていない。接続も毎回新しく張るので、待ち受けを閉じた後に来た要求は refused になる。まだ何も送っていないので、POST も隣へ振り直される。drain が意味を持つのは、LB が readiness を見て外すまでに時差がある構成（Kubernetes の Endpoints など）
- **1台では救えない**: graceful shutdown が救うのは処理中の要求だけ。止まってから次の Go が待ち受けるまでの空白（約 1 秒）の失敗は、ステップ1と同じく残った

## ステップ3: web（Node）の止め方

Next.js 16.4.3 の `server.js` は、自分で SIGTERM を受ける。受けると次の順に動く。

1. `server.close()`: 待ち受けを閉じ、処理中が終わるのを待つ
2. `nextServer.close()`
3. `process.exit(143)`

つまり、ステップ2の B（Shutdown だけ）と同じ形。

[step3.sh](lab/step3.sh) で、edge の後ろに web と web2 を置いた。Go の `/timeline` を 300ms 遅らせ、画面に 20 RPS をかけながら、web → web2 の順に restart した。`ROLL_WAIT` は、1台目が直に答えるようになってから2台目を止めるまでに待つ秒数。SSE は BFF 経由で 50 本張り（[step3/main.go](lab/step3/main.go)）、`LAB_WEB_SHUTDOWN=plain` で直す前の動きに戻せる。記録の要点は [out3/result.txt](lab/out3/result.txt)。

直したのは2か所。

- [instrumentation.ts](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/web/src/instrumentation.ts): SIGTERM の後の応答に `Connection: close` を付ける。Next.js は `http.Server` を外に出さないので、`http.Server.prototype.emit` を包んだ
- [api/events/route.ts](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/web/src/app/api/events/route.ts): SIGTERM で、中継している SSE の本文を終わらせ、Go への fetch を取り消す。止める途中に来た `/api/events` には 503 を返す。張り直しの `Last-Event-ID` は Go まで届く

| 条件 | 失敗（画面、2回） | restart（web / web2） | ExitCode |
|---|---|---|---|
| 1台・直す前 | 170・46（502 と EOF） | 10.6〜10.9s | 137 |
| 1台・直した後 | 61・60（502 だけ） | 3.6s | 143 |
| 2台・直す前・ROLL_WAIT 0 | 87・91（`no live upstreams` が大半） | 10.5〜10.6s | 137 |
| 2台・直した後・ROLL_WAIT 0 | 112・117（`no live upstreams`） | 5.8 / 6.6s | 143 |
| 2台・直した後・ROLL_WAIT 11 | **0・0** | 5.9 / 6.9s | 143 |
| 2台・SSE 50 本・直す前 | 145・257 | 10.9〜12.1s | 137 |
| 2台・SSE 50 本・直した後・ROLL_WAIT 11 | 213・209 | 7.4〜10.6s | 143 |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| 1台・SSE なし | edge の 502 が 20〜30 件 | 直す前 46・170 件、直した後 60・61 件 |
| 2台・SSE なし | 失敗 0、stop 1 秒未満、143 | 直す前は**毎回 10 秒で SIGKILL（137）** |
| 2台・SSE あり | stop 10 秒、137 | 10.9〜12.1 秒、137 |
| SSE を閉じた後 | 1 秒未満、143、取りこぼし 0 | 143。ただし 7.4〜10.6 秒かかり、失敗も 209・213 件 |

- **SSE がなくても止まらなかった原因は、edge の接続の使い回し**: nginx は 1.29.7 から、upstream への keep-alive と HTTP/1.1 が既定になった。edge（1.29.8）は `keepalive` を書いていなくても、web への接続を使い回す。別々の curl でも、web から見た相手のポートが同じだった
  - Node の `server.close()` は、待ち受けと、その時に空いている接続だけを閉じる
  - 負荷の間は接続が空かないので、SIGTERM の後も、使い回しの接続で新しい要求を受け続けた。止まったのは、負荷が終わって接続が空いた時（`docker kill -s TERM` から 16 秒、143）か、SIGKILL の時だった
  - SIGTERM の後に `Connection: close` を付けると、137 は出なくなった。ただ、restart は 3.6〜6.9 秒かかった
- **Go（ステップ2）で起きなかった理由**: lb（Go の前）も同じ nginx 1.29.8。ただし、Go の `Shutdown` は、要求を返し終えた接続をその都度閉じる。そのため、使い回しが待ちを長くしなかった
- **ローリング更新では、LB が戻すまで待つ**: 1台目が直に答えた時点で2台目を止めると、edge はまだ 1台目を外したままで（`fail_timeout=10s`）、両台が外れた（`no live upstreams`）。ROLL_WAIT 11 秒で 0 件になった。ステップ2の B-1 と同じ形
- **SSE ありの2台は、直した後も失敗が残った**: 失敗は、web2 を止めた 34〜50 秒目の `no live upstreams` に集中した。原因は確かめていない。web2 の SSE 50 本は、閉じた後に 503 が 45〜58 件返り、張り直しは最大 17〜20 秒かかった
  - 取りこぼし（3,000〜4,000 件）は、Go の出し直しの上限 `replayLimit = 100` を超えた分。張り直しが 10 秒を超えると欠ける

## ステップ4: expand/contract

`posts.body` を `text` に名前を変える例で測った。新版は、実験の口 `LAB_POST_COLUMN=text`（[pg/post.go](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/api/internal/social/internal/adapter/pg/post.go)）で、読み書きする列を替えたもの。

構成は lb の後ろの2台。lb（:8103）に `GET /timeline` 180 RPS と `POST /posts` 20 RPS を 40 秒かけた（[step4.js](lab/step4.js)）。手順は次のとおり（[step4.sh](lab/step4.sh)）。

1. 10 秒目にマイグレーションを流す
2. api を新版で作り直す
3. 11 秒待つ
4. api2 も新版にする

expand/contract の SQL は3つ。

| 段 | SQL | 中身 |
|---|---|---|
| expand | [step4-expand.sql](lab/step4-expand.sql) | NULL を許す列 `text` を足し、BEFORE トリガーで body と text を同期する |
| 古い行の写し | [step4-backfill.sql](lab/step4-backfill.sql) | 1,000 行ずつ写す |
| contract | [step4-contract.sql](lab/step4-contract.sql) | NOT NULL と CHECK を付け、トリガーと body を消す |

各回の後に、逆向きの同じ手順で body に戻した。

| 条件 | 失敗（約 8,000 要求、2回） | 中身 |
|---|---|---|
| (a) 一度に `RENAME` | **2,276・2,329**（GET 500 が 2,059・2,088、POST 500 が 217・241） | 10.3〜22.7 秒。11〜20 秒は毎秒 200 件、つまり全部が失敗 |
| (b) expand → ローリング → contract | 0・0（戻す向きも 0・0） | 写しは 32〜35 回、DB の中で 367〜473ms（1回 4〜59ms）。expand 0.2〜0.3s、contract 0.2〜0.5s |

[step4lock.sh](lab/step4lock.sh) では、GET の負荷の 10 秒目に `BEGIN; SELECT count(*) FROM posts;` を 10 秒開いたままにした。その 1 秒後に `ALTER TABLE posts ADD COLUMN lab_x int` を流した。

| 条件 | タイムラインの p99（1秒ごとの最大） | 詰まった区間 | ロックを待つ接続 | ALTER |
|---|---|---|---|---|
| (c) lock_timeout なし | 9,447・9,212ms（ふだんの p50 は 2〜3ms） | 11〜21 秒 | 17 | 長いトランザクションの終わりに1回で通る |
| (d) `lock_timeout = '1s'` ＋ 1 秒おいてやり直す | 約 1,000〜1,112ms | 11〜18（23）秒、遅い秒と速い秒が交互 | 17 → 0 | 4 回 `lock timeout`、5 回目で通る |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| (a) の失敗 | 1,000〜1,500 件（旧版の台の分の半分） | 2,276・2,329 件。10 秒間は全部が失敗 |
| (b) | 失敗 0、写しは 1 秒未満 | 失敗 0、写しは約 0.4 秒 |
| (c) | p99 約 10 秒 | 9.2〜9.4 秒 |
| (d) | p99 約 1 秒 | 1.0〜1.1 秒 |

- **(a) が半分でなく全部になったのは、lb が新版の台を外したから**: 新版にした api は、作り直しの間に refused を1回受けた。lb はそれで、その台を `fail_timeout=10s` の間外した。その 10 秒、全部の要求が旧版の api2 に行き、`column p.body does not exist` で 500 になった。nginx は 500 を振り直さない。ステップ2・3と同じ「受け身のヘルスチェックで台が外れる」が、ここでは被害を大きくした
- **(b) は、どの時点でも両方の版が読み書きできた**: BEFORE トリガーは NOT NULL の確かめより前に動く。そのため、新版が text だけで INSERT しても body が埋まる。写しの1回は数 ms なので、行のロックも短い
- **(c) では、`ADD COLUMN` が一瞬で終わる操作でも、待つ間に後ろを全部止めた**: ALTER は ACCESS EXCLUSIVE のロックを取るために、長いトランザクションの終わりを待つ。その ALTER の後ろに、全部の SELECT が並んだ。ロックを待つ接続は 17 で頭打ちになった。17 は、2台 × pgx の pool の上限 8 ＋ ALTER の 1。それより後の要求は Go の pool の空きを待ったので、500 にはならず遅れだけになった
- **(d) では、`lock_timeout` で詰まりが「最大 1 秒」に縮んだ**: やり直しは約 2.2 秒おき（1 秒待って諦める ＋ 1 秒の間 ＋ psql の起動）。詰まるのは、ALTER がロックを待っている間だけになった
- **往復で列の並びが変わった**: body を足し直すと、body が列の最後に回った（id・author_id・created_at・body）。[step4-restore.sql](lab/step4-restore.sql) で表を作り直し、`pg_dump -s -t posts` を作業の前と同じにした。PostgreSQL 18 では NOT NULL にも名前が付くので（`posts_id_not_null`）、名前も戻した。元の 29,731 行は本文の md5 まで同じ。測った時の投稿 5,149 行が増えた

## ステップ5: CSP

[proxy.ts](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/web/src/proxy.ts) で、要求ごとに nonce を作って CSP を付ける。Next.js は、要求の `Content-Security-Policy` の見出しから nonce を読み、自分の `<script>` に付ける。そのため、要求の見出しにも同じ値を入れた。切り替えは次の3つ。

| 口 | 値と中身 |
|---|---|
| `CSP_MODE` | `off`・`report`（Report-Only）・`enforce`（既定） |
| `LAB_XSS=1`（実験用） | 投稿の本文を `dangerouslySetInnerHTML` で描く（[PostList.tsx](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/web/src/components/PostList.tsx)） |
| `LAB_CSP=strict-dynamic`（実験用） | 直す前の方針（`'nonce' 'strict-dynamic'`）に戻す |

報告は [/api/csp-report](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/web/src/app/api/csp-report/route.ts) が受け、1行の JSON のログに出す（8KB を超えたら 413）。

[step5.mjs](lab/step5.mjs)（Playwright）で、`<img src=x onerror="window.__xss=1;fetch('/xss-ran')">` の投稿を入れ、主なページを開いた。各2回測り、2回とも同じ値だった（[out5/result.txt](lab/out5/result.txt)）。

| 条件 | XSS | ハイドレーション | 違反（1ページ） | ログイン（JS なし / あり） | SSE・クライアントでの移動 |
|---|---|---|---|---|---|
| off | **実行** | される | 0 | 通る / 通る | 通る |
| report（strict-dynamic） | **実行** | される | 11〜14（報告 114 件） | 通る / 通る | 通る |
| enforce・直す前（strict-dynamic） | 止まる | **全ページでされない** | 11〜13 | 通る / 通る（どちらもフォームの送信） | **動かない** |
| enforce・直した後（`'self'` ＋ 殻のハッシュ） | **止まる** | される | 0〜1（onerror だけ） | 通る / 通る | 通る |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| off の XSS | 実行される | 実行された |
| enforce の `/` | 止まり、報告 1 件、ほかは動く | XSS は止まった。ただし `/` もハイドレーションされなかった |
| enforce の `/login` | 殻に nonce がなく壊れる。JS なしならログインできる | 予想どおり。ただし全ページが同じだった |
| Report-Only | 何も壊れない、報告は届く、XSS は実行 | 予想どおり |
| 動的にした時の速さ | `/login` の p50 が数 ms → 20〜40ms | 動的にせずに直したので、差なし |

- **Cache Components では、全部のページが殻を持つ**: ビルドの印は、ページがどれも ◐（Partial Prerender）だった。殻の HTML はビルドの時に書かれるので、殻の `<script>` には nonce がない。`/login` では、外のチャンク 11 件のうち nonce 付きは 1 件だった。流した中身（Suspense の中）にだけ nonce が付く。`'strict-dynamic'` では `'self'` が無視されるので、殻のチャンクが全部止まった。動的な `/` を含め、どのページもハイドレーションされず、SSE も開かなかった。投稿は殻の外で流れてくるので、画面には出た
- **直し方は、殻は `'self'` とハッシュ、流した中身は nonce**: 殻の中で nonce のないインラインのスクリプトは、どのページも同じ2件（`$RT` の時刻と TURBOPACK のチャンクの登録）。web が起動の時に `.next/server/app/**/*.html` を読み、そのハッシュを許す（ビルド全体で 10 件）。作り置きは減らず、速さも off と同じだった（`/` の p50 は 36〜40ms、`/login` は 138〜162ms。[out5/load.txt](lab/out5/load.txt)）。代わりに、同じオリジンの `<script src>` は通る。`'strict-dynamic'` より弱いのは、その分だけ
- **Report-Only から入れる理由**: 強制する前に、Report-Only で、何も壊さずに違反を数えられた（114 件）。直す前の方針を強制していたら、全部のページの JS が止まっていた。ステップ4の expand/contract と同じく、方針の変更も段階を踏んで出す
- **`report-to` では報告が届かなかった**: headless の Chromium は、`report-to` と `Reporting-Endpoints` を付けると、70 秒待っても報告を1件も送らなかった。両方あると、Chromium は `report-uri` を使わない。既定は `report-uri` だけにし、`CSP_REPORT_TO=1` で足すようにした

## ステップ6: ロジックの外側

[step6.sh](lab/step6.sh)・[step6.mjs](lab/step6.mjs)（Playwright）で測った。記録の要点は [out6/result.txt](lab/out6/result.txt)。上限を替える口は次の3つで、既定は今までと同じ。

| 口 | 替えるもの |
|---|---|
| `EDGE_MAX_BODY` | edge の `client_max_body_size` |
| `LAB_ACTION_BODY_LIMIT` | web の `serverActions.bodySizeLimit`。standalone はビルドの時に設定を焼き込むので、ビルドの引数で渡す |
| `LAB_MAX_BODY` | Go の上限 |

Cookie の名前の前に付ける語は、`LAB_COOKIE_PREFIX`（空・`__Host-`・`__Secure-`）で替える。

### 本文の上限を、どの層で断るか

投稿のフォームから、20KB を Server Action で送った。

| 10KB で断る層 | 応答 | 画面 | ログ |
|---|---|---|---|
| edge | nginx の HTML の **413**。本文を読む前（`len=1099`） | エラー画面（問い合わせ番号なし） | edge の `client intended to send too large body` だけ |
| web | **500**（Next.js の中では 413） | エラー画面＋問い合わせ番号 | web の `Body exceeded 10kb limit` と digest。Go には届かない |
| Go | Go は 413 の problem、Server Action は 200 | フォームの下に「いま処理できません…」 | Go は行なし（Content-Length を見て、読む前に断る） |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| edge で断る | 読む前に HTML の 413、奥にログなし、エラー画面 | 予想どおり |
| web で断る | Next.js が断り、エラー画面、Go に届かない | 状態は 413 でなく 500 |
| Go で断る | フォームの下に「本文は … バイトまで」 | 決まり文句の「いま処理できません」 |

- **外の層ほど安く断れるが、何が起きたかを利用者に伝えられない**: edge は本文を受け取らずに断る。curl の 2MB は `Expect: 100-continue` で、送る前に断られた。ただ、画面には理由のないエラー画面しか出ない
- **Go の説明つきの 413 も、BFF が決まり文句に替えていた**: Go は `本文は 16384 バイトまでです` を返すが、BFF の `toFormState`（lib/errors.ts）が 413 を「いま処理できません」にする。12KB の本文は、Go の 280 文字の確かめ（400）に当たり、「本文は280文字以内にしてください」が出た。正しく使う人が当たるのは、この 400 の方
- 上限は2段がよい: edge は攻撃よけの大きな上限（1m）で、Go は正しい上限と説明を返す。web の bodySizeLimit を締めると、中身が見えない 500 になるだけだった

### Cookie

Set-Cookie を付けるのは web だけだった（`cookies().set` と `COOKIE_OPTIONS`）。属性は `Secure; HttpOnly; SameSite=lax; Path=/; Max-Age=604800`。

| 条件 | Chromium | Firefox | WebKit |
|---|---|---|---|
| 既定の `sid`（http://localhost） | 受け取り、ログインできる | 同じ | **受け取らず、ログインできない** |
| `__Host-sid` | 受け取る | 受け取る | 受け取らない |
| edge に `proxy_cookie_flags sid samesite=strict` | Strict に置き換わる（重ならない） | 同じ | ― |
| `BFF_SESSION_STORE=cookie` の `bff` | `sid` と同じ属性 | 同じ | ― |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| Set-Cookie を付ける層 | web だけ | web だけ |
| nginx で上書き | できる | できる |
| Secure の Cookie を http の localhost で | Chromium・Firefox は受け取り、WebKit は受け取らない | 予想どおり（`__Host-` も同じ） |

- Chromium と Firefox は、localhost を安全な文脈として扱う。WebKit は扱わない。Safari で手元を試すには、https にするか、Secure を外すしかない
- Cookie の属性は、web のコードと、nginx の両方で決められる。2か所に書くと、どちらが効いているかが見えなくなる。今は web の1か所だけにしている

### 気にしなくてよかった部分

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| `Host: evil.example`（と `X-Forwarded-Host`）で `/settings` | Location は相対か、受けた Host のまま | `location: /login`（相対）。edge が `X-Forwarded-Host` を自分で付け直す |
| 同じ Host でパスワードのリセット | メールは APP_URL | `http://localhost:8100/reset/confirm#token=…`。HTML の中にも evil.example は 0 件 |
| 見出し | `X-Powered-By: Next.js` と `Server: nginx/1.29.8` が出て、HSTS などはない | 予想どおり。`poweredByHeader: false` と `server_tokens off`（edge と lb）で版を隠した |
| 本番のエラー画面 | 中を隠す | Go を止めた `/` は digest だけ（ENOTFOUND・api:8080 は 0 件）。DB を止めた Go の 500 は detail なし |
| 文字コード・時刻 | ― | HTML は `charset=utf-8`。コンテナと DB は UTC で、画面は `Asia/Tokyo` で表示する |

HSTS・`X-Content-Type-Options`・`Referrer-Policy`・`Permissions-Policy` は付けていない（SNS の改善案に置いた）。

## ステップ7: まとめ

比べるための口（`LAB_*` の9つ）を外し、既定の動きはそのまま残した。`go test`・`tsc`・Docker のビルドが通った。2台の順の再起動（ステップ2 の C）をもう1回測った（[out2/C-final.run.log](lab/out2/C-final.run.log)）。

| 値 | 結果 |
|---|---|
| 失敗 | 0（約 6,600 要求） |
| restart | 0.76 / 0.84s |
| ExitCode | 0 |
| Go の待ち | 0.28s |
| SSE | 75 本が張り直した（平均 142ms）、取りこぼし 0 |

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 再起動の間に、失敗するリクエストの数（graceful shutdown の前と後） | 2台で、即死は POST 502 が 7・8 件、直した後は 0 件。1台では空白の 104〜255 件が残る |
| 長い接続（SSE）をどう止めるか | Shutdown だけだと 10 秒で SIGKILL。こちらから閉じれば 0.3 秒で止まり、`Last-Event-ID` で取りこぼし 0 |
| readiness を先に落とす（drain）の要否 | この構成（nginx の受け身のチェック）では差なし |
| web（Node）の止め方 | Next.js は自分で SIGTERM を受けるが、nginx の keep-alive の接続を閉じず、毎回 10 秒で SIGKILL。`Connection: close` で直した |
| expand/contract | 一度に RENAME すると 2,276・2,329 件、3段に分けると 0 件 |
| マイグレーションのロック | 長いトランザクションの後ろの ALTER で p99 9.2〜9.4 秒、`lock_timeout` ＋ やり直しで 1.0〜1.1 秒 |
| nonce の CSP で XSS が止まるか | 止まる。ただし `strict-dynamic` では全部のページの JS も止まり、殻はハッシュで許した |
| 同じ上限を、どの層で書くか | edge は読む前に断るが理由を伝えない、web は 500、Go は説明を返すが BFF が捨てる |
| Cookie の属性がどこで決まるか | web だけが付け、nginx の `proxy_cookie_flags` で上書きできる。http の localhost の Secure は WebKit だけ受け取らない |
| 気にしなくてよかった部分 | Host を替えても Location は相対・メールは APP_URL、エラー画面は中を隠す。版の見出し（`X-Powered-By`・nginx の版）だけ消した |

## 後片付け

- profile lb（api2・lb・redis）と web2 は止めて消した。api・web・edge は既定の設定で起こし直した
- `posts` は作業の前と同じ形（`pg_dump -s` で差なし）。ステップ4の負荷で投稿が 5,149 行増え、XSS の投稿は消した
- ステップ6のパスワードのリセットで、Mailpit にメールが1通残っている
- Firefox・WebKit の Playwright のブラウザは、day057/lab の node_modules に入れた
