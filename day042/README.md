# day42: メッセージング（NATS JetStream）

## ステータス

完了

注文 → 在庫 → 通知の小さな流れを NATS JetStream でつなぎ、at-least-once・ACK と再送・冪等な受け手・デッドレター・outbox を確かめる。使い捨ての実験なので `day042/` の中に置く。

## 進め方

1=準備（Core NATS と JetStream の違い）、2=注文 → 在庫 → 通知をつなぐ、3=ACK と再送・デッドレター、4=冪等な受け手、5=outbox、6=まとめ。

```sh
docker compose up -d   # NATS 2.11（-js・ストアは /data・監視 :8222）と PostgreSQL 17（:5442）
go run ./step1
go run ./step2 setup && go run ./step2 inventory & go run ./step2 notify & go run ./step2 order -n 100
go run ./step2 info   # consumer ごとの未配送の件数
go run ./step3 setup -maxdeliver 3 && go run ./step3 dlq -for 9s & go run ./step3 order -bad && go run ./step3 inventory -for 8s
go run ./step4 setup && go run ./step4 order -n 3 && go run ./step4 inventory -mode tx -crash-at 2; go run ./step4 inventory -mode tx
go run ./step5 setup && go run ./step5 inventory & go run ./step5 relay & go run ./step5 order -mode outbox -crash-at 50; go run ./step5 order -mode outbox -from 51
go run ./step5 info   # 注文・outbox の未送信・在庫が知らない注文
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

## ステップ2: 注文 → 在庫 → 通知をつなぐ

[step2/main.go](step2/main.go): stream `ORDERS`（`orders.>`・`inventory.>`）に、受け手ごとの durable consumer（`inventory` は `orders.created`、`notify`・`notify2` は `inventory.reserved` だけを見る）を作った。在庫は注文を読んで在庫を1つ引き、`inventory.reserved` を publish する。受け手は処理の後に `Ack` する。

| 試したこと | 結果 |
|---|---|
| 通知を止めたまま注文100件 | 注文・在庫は終わり（apple 1000 → 900）、`notify`・`notify2` に未配送 100 件が溜まった |
| その後で通知を起動 | 100件（id 1〜100）が全部届いた。遅れは注文から約2.1秒（待っていた時間）。`notify2` は 100 件のまま |
| 同じ consumer `notify` に2つの受け手 | 50件ずつ分け合った（A は id 1〜99、B は 2〜100） |
| 別の consumer `notify2` の受け手 | 100件全部 |

注文 → 在庫 → 通知の遅れ（50件・中央値）は、注文の間隔を空けるほど伸びた。ping/pong の往復も同じように伸びたので、Docker の VM への経路が空くと遅くなるためで、NATS の処理ではない。

| 注文の間隔 | 在庫まで | 通知まで | 参考: ping/pong |
|---|---|---|---|
| 1 ms | 0.9〜1.1 ms | 1.0〜1.1 ms | 0.47 ms |
| 10 ms | 1.8〜1.9 ms | 1.9〜2.0 ms | 0.74 ms |
| 100 ms | 2.7〜2.8 ms | 2.8〜2.9 ms | 1.60 ms |

在庫の遅れは、自分が `inventory.reserved` を publish して PubAck を受け取るまでを含むので、通知の遅れとほぼ同じになる（通知は在庫の PubAck より先に受け取っている）。

## ステップ3: ACK と再送・デッドレター

[step3/main.go](step3/main.go): consumer `inventory` の `AckWait` を 2秒にし、在庫を `stock.txt` に置いた（落ちても残るように）。

| 試したこと | 結果 |
|---|---|
| 注文3件。id=2 で在庫を引いた後、Ack の前に落ちる | 落ちた時点で在庫 998・Ack 待ち 2（id=2 と、先に受け取っていた id=3）。再起動すると約2秒後に id=2・3 が「2回目」で届き、在庫は **996**（正しくは 997。id=2 を2回引いた） |
| JSON でない注文を Ack しない（`MaxDeliver` 既定の無制限） | 0・2・4・6・8秒に配られ続けた（9秒で5回） |
| 同じく `MaxDeliver: 3` | 0・2・4秒の3回で止まり、6.4秒（最後の AckWait の後）に `$JS.EVENT.ADVISORY.CONSUMER.MAX_DELIVERIES.ORDERS.inventory` に知らせが来た。一緒に送った正しい注文は先に処理された |

- `Consume` は先にまとめて受け取っておくので、落ちると処理していない id=3 も「配ったが Ack なし」になり、再送された
- NATS にはデッドレターの置き場がない。知らせは JSON（`stream_seq`・`deliveries`）だけで、中身は入っていない。DLQ 係が `stream_seq` で ORDERS から元の注文を取り、stream `DLQ` に写した（ヘッダーに元の番号と回数）
- 諦めた注文は ORDERS に残り、Ack 済みの位置は #0 のまま進まない（その先の #2 は Ack 済み）

## ステップ4: 冪等な受け手

[step4/main.go](step4/main.go): 在庫を PostgreSQL の `stock` に移し、処理した注文 ID を `processed(order_id PRIMARY KEY)` に記録する。ステップ3と同じく、注文3件のうち id=2 の1回目で落として再起動した（正しい在庫は 997）。

| 書き方 | 落ちる所 | 在庫 | 処理済み |
|---|---|---|---|
| 記録しない | Ack の前 | 996（二重に引いた） | 0 |
| 記録と在庫を1つのトランザクション（`INSERT … ON CONFLICT DO NOTHING` が0行なら飛ばす） | COMMIT の後・Ack の前 | **997** | 3 |
| 別々に: 在庫を引く → 記録 | 2つの間 | 996（二重に引いた） | 3 |
| 別々に: 記録 → 在庫を引く | 2つの間 | 998（引き忘れた） | 3 |

- 別々に書くと、間で落ちた時に順番しだいで「二重」か「抜け」になる。1つのトランザクションなら、両方あるか両方ないかなので、再送されても正しい
- 送る側の重複（PubAck が返らず送り直す）は stream が防ぐ。100件を2回ずつ送ると、`Nats-Msg-Id` なしでは stream に 200件入り、`order-<id>` を付けると 100件で、2回目の PubAck は `Duplicate: true` だった（stream の `Duplicates` の窓は 2分）。どちらでも、受け手の記録で在庫は 900 で正しかった
- 1件の DB の処理（1,000件の中央値・2回）は、記録しない UPDATE 1つで 0.25ms、トランザクション（BEGIN・INSERT・UPDATE・COMMIT）で 0.58〜0.68ms

## ステップ5: outbox

[step5/main.go](step5/main.go): 注文のサービスが注文を `orders` に書き、在庫に知らせる。在庫はステップ4の冪等な受け手。

- direct: `INSERT orders` → publish
- outbox: `BEGIN; INSERT orders; INSERT outbox; COMMIT`。relay が `outbox` の未送信を `FOR UPDATE SKIP LOCKED` で取り、`Nats-Msg-Id: outbox-<id>` を付けて publish し、`sent_at` を付けて COMMIT する

注文 100件のうち1か所で落とした結果:

| 落ちる所 | 注文 | stream | 在庫 | 在庫が知らない注文 |
|---|---|---|---|---|
| direct: id=50 の INSERT と publish の間 | 100 | 99 | 901 | id=50（待っても直らない） |
| outbox: id=50 の COMMIT の後 | 100 | 100 | 900 | なし（relay が送った） |
| relay: outbox #50 の publish の後、`sent_at` の前 | 100 | 100 | 900 | なし |

relay が落ちると、その回の100行はどれも COMMIT されず、全部が未送信に戻る。再起動した relay は 100行を送り直し、#1〜50 の50回は PubAck が `Duplicate: true`（stream に入らない）だった。

代わりに遅れる。注文（10ms 間隔）から在庫が引かれるまで（100件の中央値・2回）:

| | 遅れ | relay の1回 |
|---|---|---|
| direct | 5.3〜5.8 ms | — |
| outbox・100ms ごとに見る | 75〜83 ms | 平均 8.3 行・13 ms |
| outbox・10ms ごとに見る | 18〜20 ms | 平均 1.1 行・4 ms |

100ms ごとだと、待ちの平均（1周 約113ms の半分）に、1回の中で前の行の publish（1行 約1.6ms）を待つ分と direct の 5ms が足され、予想の50ms より長い。間隔を縮めるほど速いが、DB を見に行く回数が増える。

## ステップ6: まとめ

送る側から受け手まで、落ちる隙間ごとに守り方が違う。

| 隙間 | 起きること | 守り方 | 実測 |
|---|---|---|---|
| 受け手がいない・止まっている | Core は捨てる | JetStream の stream と durable consumer | 止めている間に溜まった100件が、起動後に全部届いた |
| 注文の DB と publish の間 | 注文はあるのに知らせが出ない | outbox（同じトランザクションで書き、relay が送る） | direct は在庫 901（抜け）、outbox は 900 |
| publish と PubAck の間・relay の印の前 | 送り直しで重複 | `Nats-Msg-Id`（stream の重複の窓 2分） | 200件 → 100件、relay の送り直し50回を弾いた |
| 受け手の処理と Ack の間 | 再送で二重に処理 | 処理済みの記録と処理を1つのトランザクション（冪等） | 記録なし 996、1つのトランザクション 997 |
| 何度やっても失敗する | 無制限に配られ続ける | `MaxDeliver` と、advisory を受けて DLQ に写す係 | 3回で止まり、`DLQ` に1件 |

- at-least-once は「消えない代わりに重複する」で、outbox も「必ず送る」であって「1回だけ送る」ではない。どの段も、重複を受け手の冪等で吸収する前提で組む
- 2つの書き込みを別々にすると、間で落ちた時に順番しだいで「二重」か「抜け」になる。1つのトランザクションに入らない組（DB と NATS）は、outbox で DB の側に寄せる
- 代わりに払うもの: PubAck の往復（同期で1件 156µs、非同期で 3.5µs）、受け手の DB の処理（0.25 → 0.6ms）、outbox の遅れ（direct 5ms → relay を100ms ごとに見て約80ms）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| at-least-once | JetStream は stream に残し、Ack がなければ AckWait の後に配り直す。後から来た受け手も全件読める。Core は購読者がいなければ0件 |
| ACK と再送 | Ack の前に落ちると、先に受け取っていた未処理の分ごと再送された。「n 回目」は配った回数 |
| 冪等な受け手 | 処理済みの ID と在庫を1つのトランザクションで書くと、再送されても正しい（997）。別々に書くと 996 か 998 |
| デッドレター | NATS に置き場はない。`MaxDeliver` で止め、advisory の `stream_seq` から元の注文を取って `DLQ` の stream に写した |
| outbox | DB と publish の間で落ちても抜けない。代わりに relay の間隔の分だけ遅れ、送り直しが増える |

## 後片付け

`docker compose down -v` で NATS と PostgreSQL（ボリュームごと）を消し、ビルドした実行ファイルを消した。再現する時は「進め方」のコマンドで立て直す。
