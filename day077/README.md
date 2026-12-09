# day77: 監視ツールの比較表（Sentry・LGTM・Elastic・クラウド標準）

アイデアメモの「計測・監視」。SNS の OTel の計装（day26）は変えずに、送り先だけを切り替えて、LGTM（day10）・Elastic（day53）・Sentry（day12）・クラウド標準（GCP の Cloud Logging / Monitoring / Trace）を比べる。クラウド標準は GCP だけで確かめた（AWS は day5 で ALB を含め 16 個の部品が要り、ALB に時間課金があるため）。

1=クラウド標準を先に見る、2=Collector で LGTM と Elastic に配る、3=Sentry に OTLP で送る、4=SNS から Cloud Trace / Logging へ、5=同じ障害を4つで追う、6=まとめと片付け

## ステータス

進行中

## ステップ1: クラウド標準を先に見る（計装なしの Cloud Run）

day5 の Terraform を [cloudrun/](cloudrun/) に写し、day4 の qr-api（OTel なし。ログは `log.Println` で stderr にただの文字列）を Cloud Run に出した。200 を 20 件・400 を 5 件・404 を 3 件送り、その後で `traceparent`（記録する印 `-01` 付き）を付けて 5 件送った。数えるのは [cloudrun/check.sh](cloudrun/check.sh)（Trace API と Monitoring API）と `gcloud logging read`。

| 種類 | 出たか | 中身 |
|---|---|---|
| リクエストのログ（`run.googleapis.com/requests`） | 出た（28/28） | 状態・時間・UA。重さは前段が付ける（200 → INFO、4xx → WARNING） |
| アプリのログ（`run.googleapis.com/stderr`） | 出た | 重さは空（DEFAULT） |
| メトリクス（Cloud Monitoring） | 出た | `run.googleapis.com/` で 49 種類。`request_count` は 20・5・3 で送った数と同じ。1分ごとの区切りで、2〜3 分で揃う |
| トレース（Cloud Trace） | 出ない | `-01` を付けても 0 件。API は `_Trace bucket not found`（一度も入っていない） |

- 前段がするのは **trace の ID を付けることだけ**。リクエストのログの `trace` の欄には、送った `traceparent` の ID がそのまま入る（付けない時は前段が作る）。スパンはアプリが送らない限りできない
- stderr はログの名前が分かれるだけで、重さは付かない。重さには JSON の `severity` の欄が要る（day9 の journald と同じ）。「エラーが増えた」はリクエストのログの重さとメトリクスで、計装なしでも分かる
- 最初、`request_count` の 200 が 23 件になった。同じプロジェクトの別のサービス（課金を止める関数）の3件を数えていたためで、`service_name` で絞ると合った

## ステップ2: Collector で LGTM と Elastic に配る

[collector/](collector/) に、SNS の compose に重ねる [compose.yaml](collector/compose.yaml)（collector-contrib 0.166.0・Elasticsearch 9.2.0・Kibana 9.2.0）と [config.yaml](collector/config.yaml)（otlp → batch → `otlphttp/lgtm` と `elasticsearch` に fan-out）を置いた。アプリは `OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318` に替えるだけで、コードは変えていない。負荷は [load.js](collector/load.js)（k6 で `GET /` を 200 回。1回でトレース2本・スパン約 25 個）、数えるのは [count.py](collector/count.py)。

| 回 | 条件 | Tempo のスパン | ES のスパン |
|---|---|---|---|
| A | 両方動いている | 5,007（トレース 400） | 5,007（400 本とも両方にある） |
| B | ES を止めた | 5,005 | 0（戻した後も 0） |
| C | LGTM を 55 秒止めた | 5,005（戻した後に全部） | 5,005 |

- 送り先ごとに独立していて、片方の故障はもう片方に移らない。止めた側の扱いは exporter で違う: `otlphttp` は 6〜10 秒ごとに送り直し（待ち行列の既定 1,000）、失ったのは 0。`elasticsearch` は名前を引けない失敗を送り直さず `Exporting failed. Dropping data.` で 5,005 件をすぐ捨てた（待ち行列の既定は 10）
- Kibana の Discover（ES|QL）では全部見えたが、**APM の画面は空**。OTel の形のまま入れたデータ（`traces-generic.otel-default`）を APM の画面は読まない。データは OTLP で移せても、製品の画面は製品の受け口を前提にしている
- 0.166 では `mapping: {mode: otel}` が `'mapping' has invalid keys: mode` で書けない（既定が otel）。batch と exporter の両方でまとめると、二重にまとめる警告が出る

| 静かな時 | メモリ |
|---|---|
| lgtm（1つ） | 749 MiB |
| Elasticsearch（ヒープ 512m）+ Kibana | 910 + 655 = 1,565 MiB（**2.09 倍**） |
| Collector | 78 MiB |

1 万スパンの置き場所は ES 1.8 MB・Tempo 2.0 MB で差がなかった（day53 のログの 3.4 倍の差は、この量では出ない）。

## 確かめたいこと（着手前に書いたもの）と結果

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 計装なしの Cloud Run で自動で見えるもの（リクエストのログ・アプリのログ・メトリクス・トレースの4つのうち） | 1〜2つ | 4つ全部 | **3つ**（トレースだけ出ない） |
| stderr のただの文字列の重さ | DEFAULT | ERROR | **DEFAULT** |
| ES を止めた時、LGTM に届くスパン | 変わらない | 変わらない | **変わらない**（5,005 / 5,007。ES の分は捨てられた） |
| ES + Kibana のメモリは lgtm の何倍 | 1.5〜3 倍 | 1.5〜3 倍 | **2.09 倍** |
