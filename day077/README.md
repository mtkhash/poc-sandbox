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

## 確かめたいこと（着手前に書いたもの）と結果

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 計装なしの Cloud Run で自動で見えるもの（リクエストのログ・アプリのログ・メトリクス・トレースの4つのうち） | 1〜2つ | 4つ全部 | **3つ**（トレースだけ出ない） |
| stderr のただの文字列の重さ | DEFAULT | ERROR | **DEFAULT** |
