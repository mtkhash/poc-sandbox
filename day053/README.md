# day53 Elastic Stack のログ（Elasticsearch + Kibana と LGTM）

同じログを Elasticsearch + Kibana と LGTM に配り、全文の索引で自由に引く方法と、ラベルだけ索引して軽くする方法を比べる。使い捨ての実験なので `day053/` の中に置く。

## まとめ

```
ES      : 重いが、どの項目でもすぐ探せる。落ちても欠けなかった
Loki    : 軽いが、ラベルで絞れない検索は全部読む。既定の上限に当たると静かに欠ける
選び方  : データの意味でなく、どう探すかで選ぶ。数えるだけならメトリクス
ID      : ES では索引の 42%。Loki のラベルにすると壊れる
監査ログ: どちらも正本にしない。DB と同じトランザクションで書く（day42 の outbox）
```

| 100 万行 | Elasticsearch | Loki |
|---|---|---|
| ディスク（生 270MB） | 195.8MB | 57MB |
| 投入 | 1,951 行/秒 | 14,224 行/秒 |
| 画面込みのメモリ（静かな時） | 約 1.9GB | 約 0.7GB |
| サービスと時間で絞って読む | 23ms | 153ms |
| `service` で絞って語を探す | 15ms | 37ms |
| ID・稀な語を全体から探す | 9〜25ms | 1.0〜1.2 秒 |
| ステータスごとの件数 | 9ms | 3 秒 |
| 画面で `trace_id` を探す | 0.33 秒 | 5.65 秒（`service` で絞ると 0.60 秒） |
| 1 人分の行を消す | 206ms（容量は書き直しで戻る） | 約 5 分 |

サービスごとの構成なら、全部を Loki に入れ、エラーや業務の出来事だけ Collector で ES に分けるのがよい。サービスをまたいで追う入口はトレース（day10）で、サービスと時刻が分かれば Loki を絞れる。

## 進め方

1=準備と配線、2=大量のログを入れる、3=引く速さ、4=ラベルと項目を増やして壊す、5=Kibana と Grafana の画面、6=保持とまとめ

```sh
docker compose up -d     # Elasticsearch :9253・Kibana :5653・Grafana :3053・Loki :3153・Collector :4353
# ステップ1 だけ SNS の api から送る（SNS が動いていて sns_default がある時）
(cd ../products/sns && OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318 LAB_LOG=1 docker compose up -d --no-deps api)
node step1.mjs
(cd ../products/sns && docker compose up -d --no-deps api)   # 元に戻す
node step2.mjs es        # 100 万行を ES へ（約 9 分）
docker compose stop es kibana && node step2.mjs loki   # 100 万行を Loki へ（約 1 分。VM 4GB では同時に動かさない）
sh step2-size.sh         # ディスクの大きさ
node step2-bulk.mjs logs-bench.otel-default 100000     # Collector を通さず ES に直接入れる
docker compose start es; node step2.mjs dump /tmp/lines.ndjson; node step3.mjs /tmp/lines.ndjson   # 5 種類の探し方を比べる
node step4-es.mjs        # 項目名を 2,000 種類に増やす
node step6-es.mjs        # ILM で消える時間と 1 行の削除
LOKI_CONFIG=loki-step6.yaml docker compose up -d --force-recreate --no-deps lgtm; AGE_H=48 SVC=old48- node step2.mjs loki 20000; node step6-loki.mjs   # 保持と delete API
node step5.mjs grafana <from> <to>; node step5.mjs kibana <from> <to>   # 画面の調査を Playwright で（片方ずつ。Kibana はデータビュー day53 を先に作る）
sh step4-loki.sh ラベルなし ""; sh step4-loki.sh 既定 1   # user_id をラベルにする。上限なしは loki-config.yaml の limits_config に max_global_streams_per_user: 100000 を足す
```

## ステップ1 準備と配線

Elasticsearch・Kibana 9.2.0、`grafana/otel-lgtm` 0.38.0、Collector 0.162.0。Collector が SNS の api のログを1か所で受け、2か所へ配る。

| | 予想 | 結果 |
|---|---|---|
| 届く行数（100 行） | どちらも 100 | ES 100・Loki 100 |
| 検索に出るまで（ES） | 1〜2 秒 | 既定 11.8〜12.4 秒、`flush_timeout: 1s` で 1.8〜2.9 秒 |
| 検索に出るまで（Loki） | 約 1 秒 | 0.5〜1.3 秒 |
| メモリ（ES） | 1.5GB | 1.13GB |
| メモリ（Kibana） | 800MB | 665〜762MiB |
| メモリ（lgtm） | 800MB | 629〜740MiB |
| メモリ（Collector） | 100MB | 49〜80MiB |
| 合計 | 3.2GB | 約 2.6GB |

- **ES の 12 秒は Collector で待っている**。ES exporter は既定で 10 秒か 1MB まで溜めて送る（`sending_queue.batch.flush_timeout`）。ここに api の送信の待ち（約 1 秒）と refresh（1 秒）が足される。1 秒にすると約 10 秒縮む。少ないログほど 10 秒待つので目立つ
- **同じ1行が別の形で入る**。`slog.Info("req", "path", ...)` の本文は `req` だけ

| | 本文 | `path` | `service.name` |
|---|---|---|---|
| ES | `body.text`（`match_only_text`） | `attributes.path`（`keyword`） | `resource.attributes` |
| Loki | 行の本体 `req` | structured metadata | ラベル `service_name` |

- **両方とも、本文を探しても `path` は当たらない**。Loki の `|= "..."` は本文だけを見る。ES の `keyword` は語に切らず値全体で持つので、部分一致の `match_phrase` は当たらない。`path` の項目を指定して、Loki は `| path=~"..."`、ES は `prefix` で探す
- **ES が OTel のログ用の既定を選ぶ**。データストリーム `logs-generic.otel-default`、`index.mode: logsdb`、`best_compression`、ILM のポリシー `logs`。Loki のラベルは `service_name` の1つだけ
- ライセンス: 3つの LICENSE で確かめた。Elasticsearch・Kibana の既定は AGPLv3・SSPL・ELv2 の3択（ファイルごとに ELv2 だけのものもある）、Loki は AGPLv3

## ステップ2 大量のログを入れる

`gen.mjs` が決まった乱数で同じ 100 万行を作る（サービス 5 種・`user_id` 1 万種・ランダムな `trace_id`）。生のログは 270MB（1 行 283 バイト）、gzip で 51MB。Collector の別々の口から1か所ずつ流した。

| 100 万行 | 予想（ES） | 結果（ES） | 予想（Loki） | 結果（Loki） |
|---|---|---|---|---|
| ディスク | 80MB | 195.8MB | 40MB | 57MB（WAL 280MB は別） |
| 投入 | 2 万行/秒 | 1,951 行/秒 | 3 万行/秒 | 14,224 行/秒 |
| 全部入るまで | 50 秒 | 513 秒 | 33 秒 | 73 秒 |
| メモリの最大 | 1.5GB | 1,471MiB | 1GB | 2,641MiB（lgtm 全体） |

- **ES のディスクの内訳**（`_disk_usage`、計 195.8MB）: `_source` 63.7MB、`trace_id` 55.1MB、`span_id` 27.5MB、`url.path` 21.6MB、`body.text` 4.1MB。**ランダムな ID の索引が 42% を占める**。本文の索引は 4.1MB しかない
- **ES は ES の中で詰まる**。Collector の CPU は 2.7%、ES は 400〜490%。書き込みスレッドは Lucene の `flush` にいて、時間の約 6 割が CPU 以外の待ち。100 万行で 1 行あたり CPU 時間 2.9ms、マージ 284 秒、refresh 156 秒
- 直接の `_bulk` は 10 万行で 6,330 行/秒（logsdb）、5,703 行/秒（素の索引）で、logsdb は遅くしていない。Collector 経由の 10 万行は 2,165〜2,560 行/秒
- Loki の 14,224 行/秒には、100 万行で 2〜7% の再送の重複が混ざる（下）

### Loki の既定の設定で失敗すること

| 起きたこと | 原因 | 結果 | 直し方 |
|---|---|---|---|
| 特定の束が永久に入らない | distributor → ingester の gRPC は 4MB まで。8192 行の束が 4.4〜5.1MB になる | 100 万行で 27 万行しか検索に出ない。断られた数は 0 | Collector の束を 2,000 行に |
| 既定の取り込みの上限 | `ingestion_rate_mb: 4` | 20 万行で 7 万行が `rate_limited`。再送で全部入り 13,773 行/秒 | 上げる |
| 再送の重複 | ingester の待ちが `DeadlineExceeded` になり束ごと再送 | 100 万行が保存 107 万・検索 102〜103 万 | 冪等でない（day42）ことを前提にする |
| lgtm が膨らむ | 中の Collector が再送の束を抱える（約 1GB。Loki は約 640MB） | lgtm 2.6GB で VM 3.84GiB を超え、**ES が OOM で落ちた**（exit 137） | 別の VM に分けるか上限を付ける |

- **Loki の `lines_received` は保存した数ではない**。再送も数えるので 161 万まで増えた。保存の確認は検索で数えるか `chunk_entries` を見る
- **失敗は静かに起きる**。lgtm は Loki と中の Collector のログを既定で捨てるので、`ENABLE_LOGS_LOKI`・`ENABLE_LOGS_OTELCOL` を付けて初めてエラーの文言が見えた
- ES は OOM で落ちた後も 100 万件で欠けなかった。起動後の復旧の間はシャードが red で、`_count` は 503

## ステップ3 引く速さ

入った 100 万行を引いた（ES は 1 セグメントにマージ済み、Loki は flush 済み）。値は 2〜6 回目の中央値で、HTTP の往復込み。

| 探し方 | 予想（ES） | ES | 予想（Loki） | Loki | 差 | Loki が読んだ行 |
|---|---|---|---|---|---|---|
| A. `service=api` の 5 分の 100 行 | 20ms | 22.9ms | 50ms | 153ms | 7 倍 | 10,628 |
| B. 本文の稀な語（10 行） | 10ms | 17.6ms | 1 秒 | 1,161ms | 66 倍 | 108.8 万 |
| B2. B を `service=mailer` に絞る | | 14.6ms | | 37ms | 3 倍 | 32,016 |
| C. `trace_id` で 1 行 | 5ms | 9.1ms | 1.5 秒 | 1,023ms | 112 倍 | 109.0 万 |
| D. `user_id` で探す | 5ms | 25.2ms | 1.5 秒 | 1,213ms | 48 倍 | 108.9 万 |
| E. 1 時間のステータスごとの件数 | 100ms | 9.1ms | 1.5 秒 | 2,965ms | 326 倍 | 105.3 万 |

1 回目は ES 65〜127ms、Loki は A 196ms・B2 69ms・ほか 1,054〜2,428ms。D の行数は ES 89・Loki 94（再送の重複）。

- **Loki の時間は読んだ行数で決まる**。B・C・D は同じ 320MB を約 320MB/秒で読むので 1.0〜1.2 秒に揃った。B2 はラベルで 3% に絞り、時間も 3%（37ms）になった。**探す語の珍しさは効かず、ラベルで絞れるかだけが効く**
- **E は読むだけより 2.5 倍遅い**（106MB/秒）。行ごとに structured metadata を取り出して数える。ES は docValues を読むだけなので 9.1ms
- ES は C・E が速い（`took` 2〜3ms）。D は 89 行の本文を返す分だけ遅い（`took` 15ms）
- 同じ VM で交互に測ると、Loki の直後の ES は約 75ms に見えた。分けて測ると 9〜25ms

## ステップ4 ラベルと項目を増やして壊す

**Loki**: 10 万行で、`user_id`（1 万種）をラベルにした。束はサービスとの掛け算になる。

| 10 万行 | ラベルなし | ラベル・既定の上限 | ラベル・上限なし | 予想（上限なし） |
|---|---|---|---|---|
| 検索に出た行 | 100,000 | **19,965** | 100,000 | 100,000 |
| 束 | 5 | 5,000（上限） | 34,702 | 10,000 |
| 投入 | 22,022 行/秒 | 265 行/秒 | 2,361 行/秒 | |
| Loki のメモリ | 419MiB | 327MiB | 1,089MiB | +500MiB |
| チャンクの実データ | 5.7MB | 4.3MB | 26.4MB | 30MB |
| ファイル数 | 14 | 5,001 | 34,703 | |
| ディスク（`du`） | 5.7MB | 40MB | 279MB | |
| `user_id` で探す（ラベル） | | | 18〜60ms（読んだ 8 行） | 5ms |
| `user_id` で探す（metadata） | 239ms | 2,231ms | **60 秒で 504** | |
| 本文の語を全体で探す | 283ms | 501ms | **60 秒で 504** | |

- 既定の上限では `stream_limit` が 32.5 万回出て 8 割が欠けた
- ラベルは絞れる検索だけ速くし、**絞らない検索を壊す**。読むチャンクが 14 個から 34,703 個になる
- ファイルが小さいので、`du` は実データの 10 倍以上になる
- `trace_id` のような ID はラベルにせず structured metadata に入れるのが正しい。代わりに探すのは全読みになる（ステップ3）

**ES**: 2 万件に 5 個ずつ、`attr_0`〜`attr_1999` を入れた。

| | OTel のログ用（`logs-*`） | 素の索引 |
|---|---|---|
| 書き込みのエラー | **0** | 19,870（`Limit of total fields [1000]`） |
| 保存された文書 | 20,000 | 130 |
| 定義された項目 | 878 | 497 |
| 超えた項目で探す | 0 件（`_source` にはある） | |
| 記録 | 19,469 件に `_ignored` | |

- 上限 1,000 を超えると、`ignore_dynamic_beyond_limit` で黙って索引しなくなる。文書は欠けないが、探しても当たらない
- 例: `attr_0` は 1 万件中 34 件の `_source` にあるのに、`attributes.attr_0` の検索は 0 件
- 気づく口は `_ignored`。データストリームの `failure store` は有効だが空のまま

## ステップ5 Kibana と Grafana の画面

同じ調査を画面で行い、裏のクエリの本数と、最初から最後のクエリが返るまでの時間を測った。VM に全部は入らないので、片方ずつ動かした。

| | 予想（Kibana） | Kibana（KQL） | 予想（Grafana） | Grafana（LogQL） |
|---|---|---|---|---|
| 全サービスの 5xx（1 時間） | 0.5 秒 | 0.78 秒 | 3 秒 | 4.85 秒 |
| `service` で絞る | 0.5 秒 | 1.55 秒 | 0.2 秒 | 0.32 秒 |
| `trace_id` | 0.5 秒 | 0.33 秒 | 1.5 秒 | 5.65 秒 |
| `trace_id` を `service` で絞る | | 0.34 秒 | | 0.60 秒 |
| 裏のクエリ | 2〜3 本 | 2〜4 本 | 2〜3 本 | 2 本 |
| 画面の部品のメモリ | 750MiB | 847〜990MiB | 330MiB | 235MiB |

![Grafana](img/step5-grafana-1.png)
![Kibana](img/step5-kibana-1.png)

- **画面が違っても調べられることは同じ**。5xx は Kibana 20,042 行、Grafana 20.3K 行（再送の重複）で、棒グラフもほぼ同じ形
- **Grafana は 2 本を同時に投げる**。行の一覧（1,558ms）と棒グラフ `sum by (level, detected_level) (count_over_time(...))`（4,845ms）。遅いのは棒グラフで、`trace_id` では API で 1 秒の検索が 5.6 秒になった
- **Grafana の Logs volume はクエリの費用を先に見せる**。`This query will process approximately 486.3 MiB`
- Kibana の KQL は `term`・`range` の `bool` クエリになる。`trace_id` は 130ms と 197ms の 2 本
- ES のメモリは 1.7GiB まで増え、`mem_limit` 1800m では OOM になった。上限を付けても、合計が VM に入らなければ守れない

## ステップ6 保持と削除

| | 予想（ES） | 結果（ES） | 予想（Loki） | 結果（Loki） |
|---|---|---|---|---|
| 既定の保持 | 消えない | そのとおり（`logs` は rollover 30d・50GB だけ） | 消えない | `retention_period: 0s` |
| 短い保持 | 数分で動く | rollover 30 秒・削除 1 分で 108 秒後に 0 件 | 24 時間未満は断られる | `1h` は `--verify-config` を通る |
| 消える単位 | 索引 | 索引 | チャンク | 古い行と新しい行が混ざると残る |
| 1 人分の行を消す | すぐ消える | 89 行を 206ms。検索はすぐ 0 件 | 待たされる | 約 2 分で `processed`、約 5 分で検索から消えた（`delete_request_cancel_period: 30s`） |

- **ES の削除は印だけ**。削除後の `docs.deleted` は 178 のまま（1 行が内部で 2 文書）、大きさも同じ。`only_expunge_deletes` は 10% 未満の削除を対象にせず何もしない。`max_num_segments=1` の書き直し（10 秒）で印が 0 になる
- **Loki は同じ束の最新より約 1 時間古い行を断る**（`too_far_behind`、永久エラー）。新しい順に入れた 48 時間前の 2 万行が全部断られた。止まった後の追いつきや古いログの流し込みでは、新しい行より先に入れる必要がある
- **保持は確かめきれなかった**。`retention_period: 1h`・`retention_enabled: true` で compactor は動いた（成功 11 回）が、別の束にした 48 時間前の行も約 28 分では検索から消えず、チャンクが 8 → 7 個に減っただけ。古い日の索引が `chunks/index` に出ていなかった

## 確かめたいことと結果

| 確かめたいこと | 結果 |
|---|---|
| 同じログを両方に入れられるか | Collector で 100 行が両方に届く。ES は既定で 12 秒遅れる |
| 全文の索引は重く、Loki は軽いか | ディスク 3.4 倍、投入 7 倍。ただし重いのは本文でなく ID |
| Loki はどの検索に弱いか | ラベルで絞れない検索。語の珍しさは効かない |
| 同じ調査が画面でできるか | できる。件数も棒グラフもほぼ一致 |
| ログは欠けるか | Loki の既定の設定で欠ける（4MB の gRPC、ストリーム 5000）。ES は項目が探せなくなる |
| 古いログをどう消すか | ES は ILM で 108 秒。Loki は確かめきれなかった |
| ライセンス | Elasticsearch・Kibana は AGPLv3・SSPL・ELv2 の選択、Loki は AGPLv3 |

## 後片付け

`docker compose down -v` でコンテナとボリュームを消し、Elasticsearch と Kibana のイメージも消した。`docker builder prune` で Docker の空きを 88% → 44% にした。SNS の api は送り先と `LAB_LOG` を外して元の設定に戻した。VM 3.84GiB に全部は入らないので、作り直す時は ES と lgtm を同時に投入しない。
