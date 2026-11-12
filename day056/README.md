# day56: SNS: リアルタイムの知らせ

## ステータス

完了

自分の投稿へのいいねなどを、画面を読み直さなくても届ける。SSE と WebSocket を比べ、Go・Next.js を複数台にした時の配り方（Redis の pub/sub、`cacheHandlers`）を試す。コードは [products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day56/products/sns/) を直す。

## 進め方

1=1台で SSE（Go の `/events` と BFF の中継、nginx の溜め）、2=切れた時（Last-Event-ID と出来事の表、ping とタイムアウト）、3=WebSocket と比べる、4=Go を2台に（Redis の pub/sub）、5=Next.js を2台に（cacheHandlers・全台への知らせ）、6=画面（Playwright）、7=まとめ。

```sh
cd products/sns && docker compose --profile web up -d --build
(cd day056/lab && npm install && node step1.mjs)        # いいねから届くまでを経路ごとに（idle で、開いたままいつ切れるか）
node day056/lab/step2.mjs reconnect|gap web|gap edge|ping|expire [primed]|likes   # 張り直し（Chromium の EventSource）
GO_API_URL=http://lb:8080 NOTICE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile lb up -d --build   # Go を2台に
EDGE_WEB_UPSTREAMS="server web:3000; server web2:3000;" CACHE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile web2 up -d --build   # Next.js を2台に
node day056/lab/step5.mjs stale|timing|keys|redisdown|action|sse
LOGIN_NAME_BURST=1000 LOGIN_IP_BURST=1000 docker compose --profile web up -d   # 何度もログインするので、ログインの回数の上限（day31）を緩める
node day056/lab/step6.mjs latency|tabs|handoff|bad [ms]|logout   # 画面（Playwright、alice と bob の2つのブラウザ）
```

実験の口（`LAB_*`）と WebSocket はステップ7で外した。それを使う回（step1 の raw、step3、step4、step5 の revalidate を縮めた回、step6 の noafter）は、各スクリプトの頭に書いたステップのコミットに戻して流す。

DB のボリュームが day55 以前なら `db/migrations/014_notifications.sql` を手で流す。

## ステップ1: 1台で SSE

```
ブラウザ ─Cookie─▶ edge(nginx) ─▶ BFF /api/events ─JWT─▶ Go GET /events ◀─ PUT /posts/{id}/like
                                  本文をそのまま返す        Hub: 利用者ごとに接続の channel
```

- Go の `GET /events`（仕様は `text/event-stream`、JWT だけ。API キーでは開けない）は、接続ごとに Hub（[live/hub.go](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/api/internal/social/internal/adapter/live/hub.go)）の channel を1つ持ち、届いた1件ごとに `event:`・`data:` を書いて `Flush` する。生成した応答の型は `io.Copy` で一度に書くだけなので、応答の口（`VisitGetEventsResponse` の interface）を自分の型で満たした（[events.go](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/api/internal/social/internal/adapter/httpapi/events.go)）
- いいねは、付いた時（行が増えた時）だけ、他人の投稿の書いた人に知らせる。2回目・外した時・自分の投稿には出さない（core のテスト）。Hub は読み遅れた接続に 16 件まで溜め、超えたら捨てて、書き込みの側を待たせない
- BFF の [/api/events](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/web/src/app/api/events/route.ts) は Cookie を JWT に替え、Go の本文（ReadableStream）をそのまま返す。ブラウザが閉じると `req.signal` で Go への接続も閉じる

いいねの PUT から、知らせが読めるまで（30 回）:

| 経路 | 予想 | 結果（中央値・最大） |
|---|---|---|
| Go に直 | 1〜2ms | 2.0ms・9.6ms |
| edge → BFF → Go、溜めない印なし（`LAB_SSE=raw`） | 届かない（nginx が溜める） | **3.8ms・7.7ms** |
| 同じ、`Accept-Encoding: gzip` | Next.js の gzip が溜めるかも | 3.0ms。圧縮されない |
| edge → BFF → Go、`X-Accel-Buffering: no` 付き | 5ms 前後 | 3.5ms・11.3ms |
| 何も送らずに開いたまま（edge 経由） | 60 秒で切れる | 60.1 秒で切れた |
| 同じ（Go に直） | 切れない | 150 秒まで続いた |

外れたのは nginx の溜めで、proxy_buffering が on でも、上流から読めた分はすぐ相手に書いていた。Go が1件ごとに `Flush` しているので、中継が溜める物が残らない。`X-Accel-Buffering` は nginx が読んで消すので、ブラウザには届かない。応答のヘッダーまでは直で 3〜4ms、edge 経由は BFF がログインの状態を読む分で 38〜53ms。黙っている接続を 60 秒で切るのは edge の `proxy_read_timeout` の既定で、ステップ2で扱う。

## ステップ2: 切れた時

知らせを表 `notifications`（[014_notifications.sql](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/db/migrations/014_notifications.sql)。id は identity）に書いてから Hub に渡し、SSE の各件に `id:` を付ける。張り直しでブラウザが送る `Last-Event-ID` を BFF が Go に渡し、Go は**先に受け口を作ってから**表のそれより後を 100 件まで出し直す。重なって受け口に来た分は、出した最大の番号以下を捨てる。ほかに、`SSE_PING`（既定 25 秒）ごとの `: ping` と、接続の時の JWT の exp で Go が閉じる仕組みを足した。

Hub は Go のプロセスのヒープに1つある値で、「利用者 id → 開いている接続ごとの channel（16 件まで入る待ち行列）」の一覧だけを持ち、出来事は溜めない。alice が1つ開いて、bob が2回いいねする間の変わり方（1台・Redis なし。最初の alice 宛ての最大の番号は 20）:

| 時点 | `Hub.subs` | channel | 表 `notifications` | ブラウザの `lastEventId` |
|---|---|---|---|---|
| alice が開く（受け口を作ってから表を読み、`id: 20` の ready を送る） | `{A: {ch#1}}` | ch#1 = [] | 〜20 | "20" |
| bob がいいね（表に書いて 21、Hub で ch#1 に入れる） | `{A: {ch#1}}` | ch#1 = [21] | 〜21 | "20" |
| alice の処理が 21 を取り出して書き、Flush | `{A: {ch#1}}` | ch#1 = [] | 〜21 | "21" |
| 接続が切れる（ch#1 を一覧から外す） | `{}` | — | 〜21 | "21" |
| 切れている間のいいね（表に 22。Hub には渡す先がない） | `{}` | — | 〜22 | "21" |
| 張り直す（`Last-Event-ID: 21`。ch#2 を作り、表の 22 を出し直す） | `{A: {ch#2}}` | ch#2 = [] | 〜22 | "22" |

表がない時は、5行目の 22 がどこにも残らなかった。受け口を表より先に作るのは、表を読んだ後・受け口を作る前に起きた分を落とさないため（重なった分は、出した最大の番号以下を捨てる）。

| 試したこと（Chromium の EventSource） | 予想 | 結果 |
|---|---|---|
| ping なしで edge に切られてから張り直すまで | 約 3 秒 | 3.07・3.06 秒（切れるのは 60.0 秒ごと） |
| web を止めた間に3回いいね（Last-Event-ID を渡す） | 3件とも届く | 3/3（id 2,3,4。届いた Last-Event-ID は `1`） |
| edge を止めた間に3回 | 同じ | 3/3。error は 3 秒ごとに 3 回、戻って open |
| 同じ、BFF が渡さない（`LAB_SSE=nolastid`） | 届かない | 0/3（web・edge とも） |
| edge が 502 を返した時 | — | EventSource が CLOSED になり、二度と張り直さない |
| ping 25 秒ごと、150 秒 | 切れない、1回 8 バイト | 切れない。25.0・50.1・75.0… 秒に 8 バイト |
| `ACCESS_TTL=1m` で開いたまま | 流れ続ける（対策の前） | Go が 59.5〜59.9 秒で閉じ、3.07 秒で張り直す。BFF が更新したトークンで開ける |
| 閉じた直後のいいね（先に1件受けていた） | 欠けない | 届いた（Last-Event-ID `20` → id 21） |
| 同じ、まだ1件も受けていない | 欠けない | **届かない**（Last-Event-ID を送らない） |
| いいねの PUT（Go に直、200 回の中央値） | +1ms 程度 | 表なし 1.53〜1.61ms → 表あり 1.88〜2.11ms（+0.3〜0.5ms） |

外れたのは「1件も受けていない接続」で、ブラウザは `id:` を受けるまで Last-Event-ID を持たないので、開いてから最初の知らせより前に切れると、その間の分は出し直せない。接続の時に、いまの最大の番号を `id:` で送れば埋まる。もう1つは 502 で、EventSource は 200 以外の応答では張り直さない決まりなので、中継が一度でもエラーの応答を返すと、知らせはページを開き直すまで止まる。web を止めた時の edge は、ほとんどの回で 502 を返さず、つながるまで待った（`proxy_connect_timeout` の既定 60 秒）。開いた接続があると `docker compose stop web` は約 10 秒かかった（止まる合図を待ってから強制で止める）。

## ステップ3: WebSocket と比べる

Next.js の Route Handler は `Upgrade` を受けられないので、WebSocket は edge の `location /ws` から Go へ直に流す。Go は Cookie を見ないので、BFF の `POST /api/events/ticket` が Go の `POST /events/tickets` から 30 秒・1回きりの切符（JWT。aud `sns-ws`・jti）をもらってブラウザに渡し、ブラウザは `/ws?ticket=…` で開く（[api/ws.go](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/api/ws.go)）。使用済みの jti はこの台のメモリにだけ覚える。Go は `github.com/coder/websocket` で、SSE と同じ Hub・出し直し（`after=N`）・ping の枠・期限で閉じる（close 4001）を共有する。

```
SSE:  ブラウザ ─Cookie─▶ edge ─▶ BFF ─JWT─▶ Go /events
WS:   ブラウザ ─切符──▶ edge ──────────▶ Go /ws（BFF は切符を渡すだけ）
```

ステップ2の取りこぼしは、Last-Event-ID のない接続に、つないだ直後に今の最大の番号を `id: N` だけの件で送って埋めた（`ACCESS_TTL=1m` で閉じた 0.5 秒後のいいねが、張り直しで届いた）。

| 試したこと | 予想 | 結果 |
|---|---|---|
| edge に Upgrade のヘッダーなし | 開けない | Go が 426 `Connection header "" does not contain Upgrade` |
| いいねから届くまで（30 回の中央値・最大） | WS 2.5ms、SSE 3.5ms | WS 2.4ms・16.9ms、SSE 4.6ms・25.9ms |
| 知らせ1件の線の上のバイト | SSE 約 100、WS 約 75 | **どちらも 97**（SSE は chunked の長さ 4＋本文 91＋2、WS は枠の頭 2＋JSON 95） |
| 接続1本のメモリ（2000 本） | Go の SSE 20KB・WS 25KB・BFF 40KB | Go の SSE **45KB**・WS **52KB**・BFF の中継 **113KB** |
| 7 つのタブで SSE（HTTP/1.1） | 7 つ目が開かない | 1〜6 は開く。**7 つ目は画面ごと読めない**（15 秒で時間切れ） |
| 7 つのタブで WS | 全部開く | 7 つとも開く |
| 切符の使い回し・31 秒後・切符なし | 401 | 401 |
| 別のオリジン（`Origin: http://evil.example`） | — | 403。ただしその切符も使用済みになる（Origin を見る前に使用済みにしている） |

バイト数が同じになったのは、WS の JSON に `"id"`・`"type"`・`"data"` の名前が入り、SSE の `id: `・`event: `・`data: ` の行の頭と、chunked の長さの行とでほぼ相殺したため。メモリは予想の2倍で、BFF の中継は Go の2.5倍になり、2000 本を閉じた後も web のメモリは下がらなかった（286 → 339MiB）。docker stats の値は閉じても下がらないので、回ごとにコンテナを起動し直して測った。6本の決まりは SSE が普通の HTTP のリクエストだから効き、7つ目のタブは知らせだけでなく画面の取得も待たされる。WS はこの決まりの外にある。

## ステップ4: Go を2台に

day34 の profile `lb` で、BFF（`GO_API_URL`）と edge の `/ws`（`EDGE_WS_UPSTREAM`。edge の設定をテンプレートにした）を lb に向けた。`NOTICE_REDIS_URL` があれば、表に書いた知らせを Redis の `sns:notices` に PUBLISH し、各台は1本の購読で受けて自分の Hub に渡す（[live/bus.go](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/api/internal/social/internal/adapter/live/bus.go)）。自分の台の分も購読から受ける。購読がつながり直したら、その台の接続をすべて閉じ（WS は close 4002）、張り直しの出し直しに任せる。切符の使用済みは `SET NX EX 30` で台をまたいで覚え（Redis に聞けなければ 503）、Origin を確かめてから使用済みにするよう直した。

| 試したこと | 予想 | 結果 |
|---|---|---|
| 2台・Redis なし、いいね 30 回 | 約半分 | SSE・WS とも **15/30**（交互に届く） |
| 2台・Redis あり | 30/30、+0.3ms | 30/30。SSE 19.7〜20.6ms・WS 10.5〜11.2ms（同じスクリプトの1台は 22.0ms・9.2ms） |
| 切符を api で使い、api2 でもう一度 | Redis なしは通る | Redis なし **101**、あり 401 |
| 別のオリジンで断った切符を、正しいオリジンで | — | 403 の後に 101（直した後） |
| Redis を止めた間のいいね（台ごとに3回） | 204 | 204。どれも約 470ms（`NOTICE_REDIS_TIMEOUT` を 50ms にしても同じ） |
| 戻った後、接続を閉じない（`LAB_NOTICE_NORESYNC=1`） | 止まっていた間の分は届かない | 各接続は自分の台の 3/6 だけ。張り直しは起きない |
| 戻った後に閉じる。流せない時は自分の台に先に渡す（`LAB_NOTICE_FALLBACK=1`） | 6/6 | **3/6 と 4/6**（672・674 などが欠けた） |
| 戻った後に閉じる。流せない時は自分の台にも渡さない（既定） | — | 6/6（2回とも）。閉じてから 3 秒で張り直す |
| 購読のつながり直しに気づくまで | — | Redis の起動から約 0.4 秒 |

外れたのは、止まっている間に自分の台の分だけ先に渡す形で、閉じて張り直しても欠けた。Last-Event-ID は「受けた中で最大の番号」なので、自分の台の 675 を受けた接続は、ほかの台で起きた 672・674 を飛び越えて「675 より後」を頼む。番号が台をまたいで1列に並ぶ時は、受けた番号に飛びを作らない（どの接続にも同じ順で渡すか、渡さずに出し直しに任せる）。代わりに、Redis が止まっている間はどの接続にも届かない。届くまでの時間は Redis を挟んでも1台と同じだった。この回のスクリプトは各回の間に 300ms 待つので、ステップ3より値が大きいが、比べるのは同じスクリプトの1台と2台にした。Redis が止まっている間の PUT の約 470ms は、エラーが `lookup redis on 127.0.0.11:53: no such host` で、Redis への時間切れの設定では変わらなかった。

## ステップ5: Next.js を2台に

compose に web2（web と同じ設定）を足し、edge が `EDGE_WEB_UPSTREAMS` の台に順に振る。`'use cache'` の置き場所を [web/cache-handler.cjs](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/web/cache-handler.cjs) にし、`CACHE_REDIS_URL` があれば作り置きの本体（`sns:cache:<key>`、期限は expire）と札の時刻（`sns:tag:<tag>` の stale・expired）を Redis に置く。なければ Next.js の既定（`createDefaultCacheHandler`、メモリ）。standalone では next.config がビルドの時に固まるので、登録は常にして、起動の時の環境変数で選ぶ。形は Next.js 16.4 の `cache-handlers/types.d.ts` と、札の判定は既定の handler（`areTagsExpired`・`areTagsStale`）に揃えた。Redis は1回 100ms で諦め、`disableOfflineQueue` でつながらない間の命令を溜めない。読めない時は、本体だけ読めても札が読めなければ出さない（消したはずの古いものを出さないため）。Go の知らせは今までどおり web の1台にだけ届く。

| 試したこと（ログインなしのプロフィール、Go に直に表示名を変えた直後に 10 回） | 予想 | 結果 |
|---|---|---|
| 2台・メモリ | 約半分が古い | 3回とも 5/10（web2 だけが古い） |
| 古いのが続く長さ（revalidate を `LAB_PUBLIC_REVALIDATE=20` に縮めた） | revalidate まで | 18.8〜19.0 秒 |
| 2台・Redis | 10/10 | 3回とも 10/10 |
| 読む時間（100 回の中央値） | +1ms | 1台・メモリ 9.7〜10.7ms、2台・メモリ 11.2〜11.4ms、2台・Redis **12.8〜14.9ms** |
| Redis を止めて 100 回 | 5ms → 30ms、画面は出る | 中央値 17.8ms・失敗 0/100 |
| Redis を戻した後 | — | 0.5〜0.7 秒で作り置きが入り、100 回の中央値 13.7〜17.2ms |
| 2台に振られる画面からいいね（Server Action）10 回 | 通る | 10/10 で 200（web2・web が交互） |
| SSE の台（web）を止める | 3 秒で張り直す | 止まって error が出てから 3.1 秒でもう1台に open。止めた間のいいねも届いた |

Redis の作り置きは1つ 400〜540 バイト（MEMORY USAGE）で、1回の読みは本体の GET と、札（自分の札とパスから決まる札の約6つ）の HGETALL を MULTI でまとめた計2往復になり、メモリより 3〜4ms 遅い。外れたのは Redis を止めた時で、`disableOfflineQueue` で命令がすぐ失敗し、100ms の時間切れも待たずに Go を呼んで描くので、作り置きがあった時と 3〜5ms しか違わなかった。ここで描く画面は Go を1回呼ぶだけなので、作り置きで省ける分も小さい。止めた計測の途中で Mac が眠り、最大の値に約 900 秒が混じったので、中央値と失敗の数だけを使った。

## ステップ6: 画面

ログイン中のヘッダーに [notices.tsx](https://github.com/mtkhash/poc-sandbox/blob/day56/products/sns/web/src/components/notices.tsx) を置き、いいねを 5 秒のトーストと未読の数で出す（[notice.png](lab/notice.png)）。6本の決まり（ステップ3）を避けるため、Web Locks の鍵 `sns-events` を取れたタブ（代表）だけが EventSource を開き、BroadcastChannel でほかのタブに配る。EventSource は Last-Event-ID のヘッダーを自分で付けられないので、全タブが最後の番号を覚え、新しい代表は `/api/events?after=N` で開き、BFF が Last-Event-ID に替える。後から開いたタブは `hello` を送り、番号を知っているタブが答える。つないだ時の番号の件は、`id: N` だけだと JS に配られず番号を読めないので、`event: ready` を付けた。CLOSED になったら、`?check=1`（204 か 401）で確かめてから 3・6・12…60 秒の間をあけて開き直し、401 ならやめる。ログアウトは、ほかのタブにも閉じさせる。

| 試したこと | 予想 | 結果 |
|---|---|---|
| bob が押してから alice の画面に出るまで（10 回） | 約 50ms | 中央値 67ms・最大 390ms（1回目） |
| alice が 7 つのタブを開く | 7 つとも読め、Go の接続は1本 | 読み込み 49〜221ms、知らせ 7/7、Go の接続 1（2回とも） |
| 代表のタブを閉じた直後（0・100・500ms）にいいね | after なしは欠ける | after あり 6/6。**after なしは 0ms だけ欠けた**（100・500ms は届く） |
| 代表の交代 | 0.1 秒以内 | 閉じてから 3〜11ms で新しい代表が要求し、23〜46ms で開く |
| edge が 502 を返す | 3 秒後に開き直し、その間の分も届く | CLOSED → 3 秒後に開き直して届いた。502 が続くと 3・6・12 秒の間で試し、戻って届いた |
| 1つのタブでログアウト | 全部閉じ、知らせは出ない | Go の接続 1 → 0、残りのタブの知らせ 0、その後の `/api/events` は 15 秒で 0 回 |

外れたのは「after なしは欠ける」で、欠けたのは閉じた直後の 0ms だけだった。新しい代表が開くまでが 23〜47ms と短く、100ms 後のいいねは新しい接続が開いた後に起きるので、出し直しがなくても届く。after が守るのは、交代の数十 ms に重なった出来事だけ。作る途中では、後から開いたタブが番号を知らずに `after=null` で開き、0ms で欠けた（`hello` を足して直した）。BroadcastChannel は、送った時に開いていたタブにしか届かない。502 の時に開いていた流れは、nginx の reload の後も古いワーカーが持ち続けて切れなかったので、api を起動し直して上流を切って作った。

## ステップ7: まとめ

実験の口（`LAB_SSE`・`LAB_NOTICE_NOTABLE`・`LAB_SSE_LOG`・`LAB_NOTICE_NORESYNC`・`LAB_NOTICE_FALLBACK`・`LAB_PUBLIC_REVALIDATE`）と、画面が使わない WebSocket 一式（`/ws`・`POST /events/tickets`・BFF の切符の口・edge と lb の `location /ws`・`EDGE_WS_UPSTREAM`・coder/websocket）を外した。products/sns は 17 ファイルで +241・−492（ほかに `api/notice.go` 22 行）。残した設定は `SSE_PING`（25s）・`NOTICE_REDIS_URL`・`NOTICE_REDIS_TIMEOUT`（200ms）・`CACHE_REDIS_URL`・`CACHE_REDIS_TIMEOUT_MS`（100）・`EDGE_WEB_UPSTREAMS`。

| 外した後に試したこと | 予想 | 結果 |
|---|---|---|
| Go・web のテスト、生成物、build | 通る | 通った。v2.yaml は変わらない。go.mod から coder/websocket が消えた |
| 届くまで（Go に直・edge 経由） | 変わらない | 2.0ms・4.8ms（ステップ1は 2.0ms・3.5ms） |
| 7 つのタブ | 7/7、Go の接続1本 | 7/7。`/api/events` を開いたのは 1 タブ。Go が web から受けている TCP の接続は 2（もう1本は画面の読み込みで BFF が使い回す接続） |
| 押してから出るまで | 変わらない | 中央値 66ms（ステップ6は 67ms） |
| edge 経由で `/ws` | 404 | Next.js の 404 |

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 着手前の予想 | 結果 |
|---|---|---|
| 中継（nginx）は SSE を溜めるか | 溜めて届かない | 溜めない（edge 経由 3.8ms） |
| 黙っている接続はどうなるか | edge が 60 秒で切る | 60.1 秒で切れた。ping 25 秒で切れない |
| 切れた間の出来事 | 取りこぼす | 表と Last-Event-ID で出し直せる。ただし1件も受けていない接続（番号なし）と 502 の後（CLOSED）は、手当てするまで欠けた |
| SSE と WebSocket の差 | WS が速く軽い | 速さは約 2ms 差、1件のバイトは同じ 97。差が出たのは、BFF を通せない・切符の認証が要る（WS）と、HTTP/1.1 の6本の決まり（SSE） |
| 接続1本のメモリ | Go 10〜25KB | Go の SSE 45KB・WS 52KB・BFF の中継 113KB |
| Go を2台にすると | 半分しか届かない | 15/30。Redis の pub/sub で 30/30。止まった間の分は、閉じて出し直させても、自分の台に先に渡すと飛び越えて欠けた |
| Next.js を2台にすると | 半分が古い | 5/10。cacheHandlers で Redis に置くと 10/10、読む時間 +3〜4ms |
| 画面のタブを増やすと | 7 つ目が固まる | 代表のタブだけが接続を持つと 7/7、交代は 23〜46ms |

## 後片付け

profile `lb`・`web2` のコンテナ（api2・lb・redis・web2）は止めて消した。実験で作った利用者（`d56*`）と、その知らせ・いいねの行は手元の DB に残っている（`down -v` で消える）。
