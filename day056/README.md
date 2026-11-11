# day56: SNS: リアルタイムの知らせ

## ステータス

進行中

自分の投稿へのいいねなどを、画面を読み直さなくても届ける。SSE と WebSocket を比べ、Go・Next.js を複数台にした時の配り方（Redis の pub/sub、`cacheHandlers`）を試す。コードは [products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day56/products/sns/) を直す。

## 進め方

1=1台で SSE（Go の `/events` と BFF の中継、nginx の溜め）、2=切れた時（Last-Event-ID と出来事の表、ping とタイムアウト）、3=WebSocket と比べる、4=Go を2台に（Redis の pub/sub）、5=Next.js を2台に（cacheHandlers・全台への知らせ）、6=画面（Playwright）、7=まとめ。

```sh
cd products/sns && docker compose --profile web up -d --build
(cd day056/lab && npm install && node step1.mjs)        # いいねから届くまでを経路ごとに
LAB_SSE=raw docker compose --profile web up -d web      # BFF が溜めない印を付けない
node day056/lab/step1.mjs idle                          # 何も送らずに開いたまま、いつ切れるか
node day056/lab/step2.mjs reconnect|gap web|gap edge|ping|expire [primed]|likes   # 張り直し（Chromium の EventSource）。条件の環境変数はスクリプトの頭
```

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
