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
```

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
