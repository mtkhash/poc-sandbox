# day53 Elastic Stack のログ（Elasticsearch + Kibana と LGTM）

同じログを Elasticsearch + Kibana と LGTM に配り、全文の索引で自由に引く方法と、ラベルだけ索引して軽くする方法を比べる。使い捨ての実験なので `day053/` の中に置く。

## 進め方

1=準備と配線、2=大量のログを入れる、3=引く速さ、4=ラベルと項目を増やして壊す、5=Kibana と Grafana の画面、6=保持とまとめ

```sh
docker compose up -d     # Elasticsearch :9253・Kibana :5653・Grafana :3053・Loki :3153・Collector :4353
# ステップ1 だけ SNS の api から送る（SNS が動いていて sns_default がある時）
(cd ../products/sns && OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318 LAB_LOG=1 docker compose up -d --no-deps api)
node step1.mjs
(cd ../products/sns && docker compose up -d --no-deps api)   # 元に戻す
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
