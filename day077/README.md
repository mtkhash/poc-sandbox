# day77: 監視ツールの比較表（Sentry・LGTM・Elastic・クラウド標準）

アイデアメモの「計測・監視」。SNS の OTel の計装（day26）は変えずに、送り先だけを切り替えて、LGTM（day10）・Elastic（day53）・Sentry（day12）・クラウド標準（GCP の Cloud Logging / Monitoring / Trace）を比べる。クラウド標準は GCP だけで確かめた（AWS は day5 で ALB を含め 16 個の部品が要り、ALB に時間課金があるため）。

1=クラウド標準を先に見る、2=Collector で LGTM と Elastic に配る、3=Sentry に OTLP で送る、4=SNS から Cloud Trace / Logging へ、5=同じ障害でアラートが発火するまで、6=まとめと片付け

## ステータス

完了

## まとめ

```
OTLP で運べるもの : トレースとログは、どの送り先にも同じ数・同じ木の形で届く（Collector の設定だけ）
運べないもの      : 製品の中心の機能。Elastic の APM の画面、Sentry の Issue と通知、GCP の Error Reporting
                    （どれも製品の受け口・SDK・スタックトレースを前提にしている）
クラウド標準      : 計装なしでリクエストのログ・stderr・メトリクスは出るが、トレースは ID だけ
欠け方            : 送り先ごとに違う（otlphttp は送り直す、elasticsearch はすぐ捨てる）
気づく速さ        : 自分で動かす Grafana が 3〜10 秒、Kibana は評価の 1 分で揺れ、GCP のログのアラートは 2 分半
```

| | LGTM（自前） | Elastic（自前） | Sentry（SaaS） | クラウド標準（GCP） |
|---|---|---|---|---|
| 計装なしで出る分 | なし | なし | なし | リクエストのログ（4xx は WARNING）・stderr（重さなし）・メトリクス 49 種類 |
| OTLP のトレース・ログ | 届く（基準） | 届く。Discover で見えるが APM の画面は空 | 届く。1本につながる | 届く。Tempo と同じ木、ログと `trace` の欄でつながる |
| エラーをまとめて追う | なし | なし | SDK のエラーのイベントだけ（OTLP では Issue 0） | Error Reporting はスタックトレースが要る（OTLP の ERROR では 0） |
| 見つかるまで | ID 3.2 秒・検索 12.7 秒 | （測っていない） | （測っていない） | ID 14.2 秒・一覧 15.1 秒 |
| アラートの発火まで | 3〜10 秒（10 秒ごと） | 14〜56 秒（1 分ごと） | OTLP では鳴らせない | 159 秒（間隔は縮められない） |
| 送り先が止まった時 | 送り直して欠けない | exporter がすぐ捨てる（待ち行列 10） | （試していない） | （試していない） |
| 重さ・お金 | 749 MiB | ES + Kibana 1,565 MiB（2.09 倍） | 無料枠に件数の上限 | 無料枠の中（量で課金） |
| 向く | 量が多い・すぐ気づきたい・お金を抑える | 自由に探す・監査 | SDK を入れて「壊れたら知る」 | そのクラウドで動かし、基盤の分も見たい |

組み合わせるなら、計装は OTel で1回書き、Collector でトレースとログを LGTM（またはクラウド標準）に送る。エラーを Issue として追うのは、Sentry の SDK を別に入れる（OTel と2つの計装になる）。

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

## ステップ3: Sentry に OTLP で送る

sentry.io にプロジェクト `sns` を作り、DSN と読むだけのトークン（`org:read`・`project:read`・`event:read`）を `day077/.env`（git の対象外）に置いた。[compose.sentry.yaml](collector/compose.sentry.yaml) の init のコンテナ（[sentry-conf.sh](collector/sentry-conf.sh)）が DSN を分解して、送り先 `https://o<組織ID>.ingest.us.sentry.io/api/<プロジェクトID>/integration/otlp` とヘッダー `x-sentry-auth: sentry sentry_key=<公開鍵>` を設定の断片に書き、Collector を `--config` 2つで起動する（[config.sentry.yaml](collector/config.sentry.yaml)。LGTM と Sentry に fan-out）。数えるのは [sentry_count.py](collector/sentry_count.py)（Sentry の API）。

DB を止めて、web の `GET /` を 10 回（画面は 200、内側の `render route`・`pg.connect` が Error）、Go の `GET /me` を 10 回（500）起こした。

| 送ったもの | Sentry に届いたか | Issue |
|---|---|---|
| Error のスパン 30 本（例外のイベント付きを含む） | 届いた（トレースの中の `span.status = error`） | **0** |
| Go の ERROR のログ 20 行 | 届いた（Logs、`severity:error`・`trace:<id>` で絞れる） | **0** |

- Issue とエラーのイベント（`dataset=errors`）は 0。Issue は SDK が送るエラーのイベントからしか作られず、指紋でのまとめ・再発の知らせ・新しい Issue の通知は、OTLP の経路では動かない
- 正常な web → api は Sentry でも1本（25 スパン。中にサービスごとの transaction が2つ）
- Go は親のない呼び出しを記録しない（`parentbased_always_off`。day26）ので、直の `/me` は最初スパン 0 だったが、ERROR のログは trace_id 付きで届いた。サンプリングはログに効かず、ログから引いてもスパンがないことがある
- Sentry は trace_id が 32 桁でないと 400（Tempo は先頭の 0 を落として返す）。trace_id のないログには、Sentry が1行ごとに別の値を付ける
- 作り直した web に edge が古い IP で転送し、その IP を取った lgtm（Grafana）が答えていた。web を作り直したら edge も起動し直す。Collector の :8888 のラベル（`server_address`）には組織 ID とプロジェクト ID がそのまま出る

## ステップ4: SNS から Cloud Trace / Cloud Logging に送る

[compose.gcp.yaml](collector/compose.gcp.yaml)・[config.gcp.yaml](collector/config.gcp.yaml) で、Collector から `otlphttp/lgtm` と `googlecloud`（traces・logs、`default_log_name: sns`）に fan-out した。認証は手元の ADC を読み取り専用でマウントした。ADC に触れる起動のコマンドは Claude Code の権限の設定で断られるので、ユーザーが自分のターミナルで打った。数えるのは [gcp_count.py](collector/gcp_count.py)、見つかるまでの秒数は [gcp_latency.py](collector/gcp_latency.py)。

`GET /` を 200 回送ると、Tempo と Cloud Trace はどちらも 419 トレース・5,120 スパンで、全部が両方にあった。無作為の 5 本の木（スパンの数・サービス・根・名前）も一致した。

| 送ってから見つかるまで（Go に自分の trace_id を付けて5回） | 範囲 | 中央値 |
|---|---|---|
| Tempo を ID で引く | 1.7〜6.2 秒 | 3.2 秒 |
| Tempo の検索 | 12.2〜15.9 秒 | 12.7 秒 |
| Cloud Trace を ID で引く | 13.3〜16.8 秒 | 14.2 秒 |
| Cloud Trace の一覧 | 12.6〜26.5 秒 | 15.1 秒 |

- Tempo は、索引にまとめる前の置き場所から ID で引けるので速い。検索はまとめるのを待つので、Cloud Trace と同じくらい
- DB を止めて Go の `GET /me` を 10 回 500 にした。ログは 10 行とも `severity: ERROR` で、`trace`（`projects/<プロジェクト>/traces/<ID>`）・`spanId` が付き、10 本ともトレースとつながった（`resource.type: generic_node`）。受け取りの遅れ（`receiveTimestamp - timestamp`）は 0.7〜1.2 秒
- **Error Reporting のグループは 0**。比べる材料として、Go の `panic` の形のスタックトレース付きの ERROR のログを1行書くと、6 秒でグループが1つできた。Sentry（ステップ3）と同じく、まとめる材料はスタックトレースで、重さが ERROR なだけでは拾わない
- Next.js は外からの `traceparent` を使わない（day26 ステップ5）ので、遅れは Go に直に送って測った
- Cloud Logging の `entries:list` は、時刻で絞らないと空のページに `nextPageToken` だけを返すことがある。これを「まだない」と読み、最初は 300 秒待っていた
- 起動時に `Google Cloud OpenTelemetry Trace exporter for Go is deprecated and will be archived after January 1st, 2027` の警告。OTLP（`telemetry.googleapis.com`）へ移るよう勧めている

## ステップ5: 同じ障害で、アラートが発火するまで

Collector から LGTM・Elasticsearch・Google Cloud の3つに配り（[config.all.yaml](collector/config.all.yaml)・[compose.all.yaml](collector/compose.all.yaml)）、条件をどれも「直近1分に api の ERROR のログが1行以上」にそろえた。

| 道具 | ルール | 評価 |
|---|---|---|
| Grafana | [grafana-rule.json](alerts/grafana-rule.json)。`sum(count_over_time({service_name="api"} \| severity_text="ERROR" [1m])) > 0` | 10 秒ごと（グループの interval） |
| Kibana | [kibana-rule.json](alerts/kibana-rule.json)。Elasticsearch query（`logs-*` の `severity_text: ERROR`） | 1 分ごと（既定の最小） |
| Cloud Monitoring | [gcp-policy.json](alerts/gcp-policy.json)。ログに合うと鳴る（`log_id("sns") AND severity=ERROR`） | 行が来るたび。通知は 5 分に1回まで |

[race.py](alerts/race.py) で DB を止め、Go の `GET /me` を 2 秒ごとに呼んで ERROR のログを出し続け、各道具が記録した発火の時刻を読んだ（起点は最初の 500）。

| | 1回目 | 2回目 | 3回目 |
|---|---|---|---|
| Grafana | 9.8 秒 | 8.0 秒 | 2.8 秒 |
| Kibana | 14.3 秒 | 55.7 秒 | 40.5 秒 |
| Cloud Monitoring | 158.8 秒 | — | — |

- Grafana と Kibana は、評価の間隔の中のどこでエラーが起きたかで揺れる（0〜10 秒と 0〜60 秒）。Kibana の 14 秒は評価の直前に当たっただけ
- Cloud Monitoring は、ログが約 1 秒で届く（ステップ4）のに、発火まで 2 分半かかった。間隔を縮める設定はない。開いた発火は自動で閉じるまで（`autoClose` の最小 30 分）次が開かないので、1回だけ測った
- Kibana のルールは `xpack.encryptedSavedObjects.encryptionKey` がないと作れない（`POST /api/alerting/rule` が 500）
- `gcloud alpha monitoring policies create` は、部品を入れるか聞いて止まった。REST（`POST /v3/projects/<プロジェクト>/alertPolicies`）で作った。発火は `GET /v3/projects/<プロジェクト>/alerts` で読める
- Sentry は、OTLP ではエラーのイベントができない（ステップ3）ので、比べられない

## 確かめたいこと（着手前に書いたもの）と結果

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 計装なしの Cloud Run で自動で見えるもの（リクエストのログ・アプリのログ・メトリクス・トレースの4つのうち） | 1〜2つ | 4つ全部 | **3つ**（トレースだけ出ない） |
| stderr のただの文字列の重さ | DEFAULT | ERROR | **DEFAULT** |
| ES を止めた時、LGTM に届くスパン | 変わらない | 変わらない | **変わらない**（5,005 / 5,007。ES の分は捨てられた） |
| ES + Kibana のメモリは lgtm の何倍 | 1.5〜3 倍 | 1.5〜3 倍 | **2.09 倍** |
| 同じ 500 を 10 回、OTLP で Sentry に送った時の Issue の数 | 1 | 0 | **0** |
| Sentry で Next.js → Go がつながるか | 1本 | 1本 | **1本** |
| 見つかるまでの遅れ（Tempo と Cloud Trace） | 同じくらい | Tempo が短い | 検索なら**同じくらい**（12.7 秒と 15.1 秒）、ID で引くなら **Tempo**（3.2 秒と 14.2 秒） |
| 500 を 10 回の後の Error Reporting のグループ | 1つ | 0 | **0**（スタックトレース付きなら 6 秒で1つ） |
| 一番速く発火するのは | Cloud Monitoring | Grafana | **Grafana**（3〜10 秒） |
| 一番遅い道具の発火までの時間 | 1 分未満 | 1〜3 分 | **1〜3 分**（Cloud Monitoring の 159 秒） |

## 後片付け

- GCP: `terraform -chdir=day077/cloudrun destroy`（Cloud Run・Artifact Registry・サービスアカウント・IAM の 4 つ）、アラートのポリシーを REST で削除。Cloud Logging と Cloud Trace に送ったデータは、保持期間（既定 30 日）で消える
- 手元: Collector・LGTM・Elasticsearch・Kibana を消し、api・web を送り先なし（`OTEL_EXPORTER_OTLP_ENDPOINT` が空・既定のサンプラー）に戻した。負荷の利用者 `day77load` は退会させ、qr-api のイメージを消した
- Sentry: `day077/.env`（DSN とトークン）を消した。トークンの無効化とプロジェクト `sns` の削除は sentry.io の画面で行う
