# day42: メッセージング（NATS JetStream）

## ステータス

進行中

注文 → 在庫 → 通知の小さな流れを NATS JetStream でつなぎ、at-least-once・ACK と再送・冪等な受け手・デッドレター・outbox を確かめる。使い捨ての実験なので `day042/` の中に置く。

## 進め方

1=準備（Core NATS と JetStream の違い）、2=注文 → 在庫 → 通知をつなぐ、3=ACK と再送・デッドレター、4=冪等な受け手、5=outbox、6=まとめ。

```sh
docker compose up -d   # NATS 2.11（-js・ストアは /data・監視 :8222）
go run ./step1
```

## ステップ1: Core NATS と JetStream の違い

[step1/main.go](step1/main.go): 購読者がいない時に1,000件送ってから購読し、送る速さを測った（Docker Desktop の NATS に Mac から接続・3回の中央値・2回測って同じ傾向）。

| | 後から購読して届いた | 1件あたり | 件/秒 |
|---|---|---|---|
| Core（返事を待たない） | 0 / 1,000 件 | 0.13〜0.22 µs | 450万〜760万 |
| JetStream 同期（1件ずつ PubAck を待つ） | 1,000 / 1,000 件 | 156 µs | 6,400 |
| JetStream 非同期（PubAck をまとめて待つ） | — | 3.5〜4.2 µs | 24万〜28万 |
| 参考: ping/pong の往復（`nc.RTT()`） | — | 190 µs | — |

- Core の `Publish` は手元の送信バッファに書くだけで戻り、購読者がいなければサーバーが捨てる（at-most-once）
- JetStream 同期の 156µs は ping/pong とほぼ同じで、大半は Docker の VM との往復。サーバーの `sync_interval` は 120秒（`/varz`）で、PubAck は fsync を待たずに返る。PubAck は「置いた」であって「ディスクに確実に書いた」ではない
- 非同期にすると往復が重なって隠れ、残りは1件ごとに stream へ書き PubAck を返すサーバーの仕事で、Core の約20倍
