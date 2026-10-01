# day10: OpenTelemetry + LGTMスタック（day6にトレースを入れる）

day9でログをJSONにし、リクエストIDでweb → apiをつないだ。その上に**OpenTelemetry（OTel）でトレース・メトリクス・ログを出し、Grafanaの手元のLGTMスタックで見る**。day9でログだけでは追いきれなかった所（nginxの `error_log` にrequest_idが付かないので、api停止時の502を1本のIDでつなげられない）を、トレースでどこまで埋められるかを確かめる。

## ステータス

進行中（2026-10-01）: ステップ2（Go APIの計装）まで完了

## 進め方（案）

1. **LGTMを立てる**: `grafana/otel-lgtm`（Loki=ログ、Grafana=可視化、Tempo=トレース、Prometheus=メトリクスが1コンテナに入っている）をday6の `compose.yaml` に追加する。OTLPの受け口（4317/gRPC・4318/HTTP）とGrafana（3000）を `127.0.0.1` に限定して公開する。本体のComposeを汚したくなければ `compose.otel.yaml` に分けて `-f` で重ねる案も
2. **Go APIの計装**: OTel SDKを入れ、HTTPハンドラー（`otelhttp`）とpgx（`otelpgx` などのtracer）を計装して、api → DBのクエリを1本のトレースにする。送り先・サービス名は環境変数（`OTEL_EXPORTER_OTLP_ENDPOINT`・`OTEL_SERVICE_NAME`）で渡し、コードに書かない
3. **nginxもつなぐ**: nginxの公式イメージに入っているOTelモジュール（`ngx_otel_module`）で、web → apiもトレースに含める。`traceparent` ヘッダーでトレースの文脈がapiに渡ることを確認する
4. **ログとトレースをつなぐ**: slogのログに `trace_id`・`span_id` を載せ、GrafanaでTempoのトレースからLokiのログへ移動できるようにする。day9のrequest_idとtrace_idをどう使い分けるか（併用するか、置き換えるか）を整理する
5. **メトリクス**: リクエスト数・レイテンシ・エラー率（いわゆるRED）をPrometheusで見て、Grafanaのダッシュボードを1枚作る。できればアラートのルールも1つ
6. **壊して調べる（day9と同じ3パターン）**: DB停止・DBが固まる（`pause`）・api停止を起こし、day9の `jq` での調査とGrafanaでの調査を比べる。特にapi停止時の502がトレース上でどう見えるか
7. **OTel Collector（余裕があれば）**: アプリとLGTMの間にCollectorを挟み、アプリのコードを変えずに送り先を差し替えられること（例: デバッグ出力を増やす、別のバックエンドに二重送信）を確かめる
8. **まとめ**

## ステップ1: LGTMを立てる（2026-10-01）

本体の `compose.yaml` は変えず、[day6/compose.otel.yaml](../day6/compose.otel.yaml) を重ねる方式にした。day8のCI（`day8-e2e.yml`）は `docker compose up` を本体だけで動かしているので、CIは今まで通り「LGTMがいない状態」で動く。後で確かめる「LGTMがいない時にapiが遅くならないか」の検証環境もそのまま残る。

```bash
cd day6
docker compose -f compose.yaml -f compose.otel.yaml up -d --build --wait
open http://localhost:3000   # Grafana
```

- イメージは `grafana/otel-lgtm:0.34.0` に固定した（2.55GB。中身はGrafana 13.2.2・Tempo 3.0.3・Loki 3.7.8・Prometheus 3.14.0・OTel Collector 0.161.0・Pyroscope 2.3.1）。`latest` だと中のバージョンが知らないうちに変わる
- 公開するのはGrafana（3000）とOTLP（4317 gRPC / 4318 HTTP）だけで、すべて `127.0.0.1` に限定した。Compose内のapi・webからは `lgtm:4318` で届くので、ホストに出すOTLPは `go run` などホストで動かすプロセス用
- healthcheck: 中の `run-all.sh` は、全コンポーネントのヘルスチェックが通ると `/tmp/ready` を作る。`test -f /tmp/ready` で判定し、`--wait` で約7秒でhealthyになった
- 起動直後のメモリは約600MiB

### 気づいたこと

- **Grafanaは既定でログインなしのAdmin**: `run-grafana.sh` が `GF_AUTH_ANONYMOUS_ENABLED=true`・`GF_AUTH_ANONYMOUS_ORG_ROLE=Admin` を設定している。実際、ログインなしで `curl localhost:3000/api/datasources` が読めた。`127.0.0.1` に限定しないと、同じLANの誰でもデータソースの設定を変えられる
- **YAMLのアンカーはファイルをまたげない**: `compose.otel.yaml` で本体の `*logging` を参照すると `unknown anchor 'logging' referenced` になった。Composeはファイルごとに解析してからマージするので、ログ設定（`max-size` など）は重ねる側にも書き直した
- **アプリの計装前に、OTLPをcurlで手で送って経路を確かめた**: `POST localhost:4318/v1/traces` と `/v1/logs` にJSONで1件ずつ送ると、どちらも200が返り、Tempo（`/api/v2/traces/<trace_id>`）とLokiの両方で読めた。Lokiでは、ログに付けた `trace_id`・`span_id` がラベルではなく **structured metadata**（ログ1行ごとの付加情報）として入っていた。これはステップ4の「トレース → ログ」で使う。中のCollectorの設定（`otelcol-config.yaml`）を見ると、受け取ったものをそれぞれTempo・Prometheus（`/api/v1/otlp`）・Lokiに送るだけの構成で、デバッグ出力（`debug` exporter）はコメントアウトされていた

## ステップ2: Go APIの計装（2026-10-01）

- [day6/api/otel.go](../day6/api/otel.go)（新規）: `setupTracing` でTracerProviderとOTLP/HTTPのエクスポーターを設定する。送り先・サービス名・サンプリングはSDKが標準の環境変数（`OTEL_EXPORTER_OTLP_ENDPOINT`・`OTEL_SERVICE_NAME`・`OTEL_TRACES_SAMPLER`）から読むので、コードには書いていない。**送り先が未設定ならトレースを無効にする**（`go test`・day8のCIなど）
- [day6/api/main.go](../day6/api/main.go): HTTPは `otelhttp.NewHandler` を一番外側に置き、リクエストのログもspanの中で動くようにした（ステップ4用）。pgxは `pgxpool.ParseConfig` → `cfg.ConnConfig.Tracer = otelpgx.NewTracer()` に変えた
- [day6/compose.otel.yaml](../day6/compose.otel.yaml): apiに `OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318`・`OTEL_SERVICE_NAME=api` を足した。`compose.yaml` だけで起動すると、apiは `トレース: 無効` で今まで通り動く
- [day6/api/otel_test.go](../day6/api/otel_test.go)（新規）: span名・`http.route` にルートが付くこと、`traceparent` を受け取るとそのトレースの続きになること（ステップ3でnginxから渡す前提）、ルートに当たらない404でも落ちないこと

1リクエストが1本のトレースになり、DBのクエリが子のspanとして入った:

```text
POST /api/links [otelhttp] 7.8ms  http.response.status_code=201 http.route=/api/links
  pool.acquire [otelpgx] 0.009ms
  INSERT [otelpgx] 3.9ms   db.query.text=INSERT INTO links (code, url) VALUES ($1, $2) ...   ← prepare
  INSERT [otelpgx] 7.1ms   db.query.text=... pgx.rows_affected=1                             ← 実行
```

### 気づいたこと

- **ミドルウェアを挟むと、span名がメソッドだけ（`GET`・`POST`）になる**: otelhttpは、処理の後に `r.Pattern`（ServeMuxが決めたルート）を見てspan名を付け直す。ただし、見るのは自分が渡した `*http.Request` だけ。間にある `withRequestLog`・`withTimeout` が `r.WithContext` でリクエストをコピーするので、ServeMuxはコピーの方に `Pattern` を書き、otelhttpからは見えない。otelhttpをmuxのすぐ外に置けば直るが、そうするとリクエストのログがspanの外になる。そこで、muxの内側の各ハンドラーを `withRoute` で包み、span名（`GET /api/links`）・`http.route`・メトリクスのラベル（ステップ5用）を付けた。TempoはspanのRED（span-metrics）を**span名ごと**に集計するので、`GET` だけだとステップ5で「どのAPIが遅いか」が分からなくなるところだった。テストは、`withRoute` を1つ外すと失敗することを確かめた
- **クエリのspanが2本ずつある**: pgxは既定で、文を準備（prepare）してから実行する（接続ごとにキャッシュする）。そのため、初回はprepareと実行の2本になる。`otelpgx` は既定でクエリのパラメーター（短縮元のURLなど）を記録しない。記録されるのは `$1` の入ったSQLだけ
- **4xxはエラー扱いにならない**: 存在しないコードのDELETE（404）は、spanのstatusが未設定（Unset）だった。サーバー側の4xxは「利用者の誤り」でサーバーの失敗ではない、というOTelの決まりで、day9で4xxをINFOにしたのと同じ考え方
- **Tempoの検索は、送ってから約40秒遅れる**: Collectorの `otelcol_exporter_sent_spans` は増えているのに、`/api/search` は空だった。IDを指定した取得（`/api/v2/traces/<id>`）ならすぐ読める。「検索で出ない = 届いていない」ではなかった。Collectorの受信・送信の数（`:8888/metrics`）で確かめる方が早い
- **LGTMが止まっていても、apiは遅くならない**: エクスポーターは `WithBatcher`（spanをためて別のgoroutineで送る）なので、LGTMを `stop` しても `pause` しても、応答は2〜7msのままだった
- **ただし、終了は遅くなっていた**: LGTMを `pause`（固まる）にして `docker stop api` すると、**10.3秒**かかった。終了時に送り残しを送り切る `tp.Shutdown` に、HTTPのシャットダウンと同じ10秒の期限を渡していたため、それを使い切っていた。`docker stop` は10秒待つとSIGKILLするので、ちょうど境目だった。トレースの送信には別に3秒の上限を付け、**3.2秒**で終わるようにした（送れなかった分は `ERROR トレースの送信に失敗しました` を出して諦める）
- **送信の失敗がINFOで出ていた**: OTel SDKのエラーは標準の `log` パッケージに出る。`slog.SetDefault` の後だとそれが `"level":"INFO"` のJSONになり、day9の「エラーはレベルで明示する」に反していた。`otel.SetErrorHandler` でslogのERRORに出し直した
- **`docker compose start api` は依存先も起こす**: LGTMを止めた状態を作ってからapiを `start` すると、`depends_on` の `lgtm` まで起動した。そのため、送信エラーがいつまでも出なかった。止めたいものは最後に止める
- **計装のコスト**: 直接の依存が1つ（pgx）から6つに、go.modの行数が5行から29行に増えた。HTTPのエクスポーターしか使っていないのに、`google.golang.org/grpc` と `grpc-gateway` が間接的に入った。apiのイメージは10.5MB → 19.5MB。コードは `otel.go` が約80行、`main.go` の変更が約30行
- **govulncheckは通ったのに、Trivyで落ちた**: PRのCIで、イメージのスキャン（Trivy）が `google.golang.org/grpc` v1.83.1 のHIGH（CVE-2026-84445、不正なRPCリクエストによるDoS）を検出した。`go mod why` で調べると、gRPCは使っていないのに、`otlptracehttp` の内部（`internal/otlpconfig`）がgrpcを読み込んでいた。govulncheckは「脆弱な関数を実際に呼んでいるか」まで見るので、gRPCのサーバーを動かしていないこのコードは対象外になる。一方、Trivyは「バイナリに入っているバージョン」だけで判定する。day7で両方入れた理由がここで出た。間接依存のまま修正版の v1.83.2 に上げた（`go get google.golang.org/grpc@v1.83.2`）。本来はOTelの側が上げるのを待つものだが、それまではgo.modで指定して先に上げられる

## 確かめたいこと

- day9の「ログ + request_id」とトレースで、見えるものがどう変わるか（502の原因がトレースで分かるか、それとも依然としてnginxのエラーログが必要か）
- 計装のコスト: 依存の増え方（day7の `govulncheck` / Dependabotの対象も増える）、コードの変更量、イメージサイズの変化
- サンプリング: 全部送るとどれだけ量が増えるか。本番ならどこで間引くか（アプリ側 / Collector側）
- Cloud Run / Fargate（day5）にそのまま持っていく場合、送り先をCloud Trace / X-Rayに変えるだけで済むか（Collectorの設定だけで済むか）
- day8のE2EテストやCIに影響が出ないか（LGTMがいない時に送信エラーでapiが遅くならないか、など）

## メモ

- 題材はday6のURL短縮サービス（web: nginx + React / api: Go + pgx / db: PostgreSQL 18）。day9で入れたslogのJSONログとnginxのJSONアクセスログが前提
- `grafana/otel-lgtm` は学習・開発用のオールインワンで、本番向けではない（データの永続化や冗長化はない）
- 比較対象のElastic Stack、Sentry、クラウド標準の監視は、ルートREADMEのアイデアメモに残したまま（今回は範囲外）
