# day10: OpenTelemetry + LGTMスタック（day6にトレースを入れる）

day9でログをJSONにし、リクエストIDでweb → apiをつないだ。その上に**OpenTelemetry（OTel）でトレース・メトリクス・ログを出し、Grafanaの手元のLGTMスタックで見る**。day9でログだけでは追いきれなかった所（nginxの `error_log` にrequest_idが付かないので、api停止時の502を1本のIDでつなげられない）を、トレースでどこまで埋められるかを確かめる。

## ステータス

進行中（2026-10-02）: ステップ4（ログとトレースをつなぐ）まで完了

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

## ステップ3: nginxもつなぐ（2026-10-01）

- [day6/web/Dockerfile](../day6/web/Dockerfile): ベースを `nginx:1.30-alpine` → `nginx:1.30-alpine-otel` に変え、`nginx.conf` の先頭に `load_module modules/ngx_otel_module.so;` を足した
- [day6/web/nginx.conf](../day6/web/nginx.conf): `otel_exporter`（`lgtm:4317`）・`otel_service_name web`・`otel_trace $otel_trace_enabled`・`otel_trace_context propagate` を追加。アクセスログに `trace_id`・`span_id` を足した。静的ファイル（`/assets/`・画面の `/`）は `otel_trace off`。span名は `otel_span_name` で `GET /api/`・`GET /{code}` にした
- [day6/web/otel-trace-off.conf](../day6/web/otel-trace-off.conf) / [otel-trace-on.conf](../day6/web/otel-trace-on.conf)（新規）: `$otel_trace_enabled` を決める `map`。イメージにはoff版を入れ、[compose.otel.yaml](../day6/compose.otel.yaml) でon版を同じパスにマウントして差し替える

web → api → DB が1本のトレースになった（nginxのspanが親になり、`traceparent` でapiに文脈が渡っている）:

```text
web  GET /api/          25.0ms  parent=-
api    POST /api/links  15.3ms  parent=web
api      INSERT         12.2ms
api        INSERT        8.0ms
api      pool.acquire    1.1ms
```

### 気づいたこと

- **OTelモジュールは無印の公式イメージに入っていない**: `nginx:1.30-alpine` の `/usr/lib/nginx/modules/` には `acme`・`geoip`・`image_filter`・`njs`・`xslt` しかない。`-otel` 付きのタグに `ngx_otel_module.so` が入っている（イメージは61.8MB → 108MB）。しかも**入っているだけで読み込まれない**。`load_module` はmainコンテキスト（`http { }` の外）にしか書けず、`conf.d/*.conf` は `http { }` の中で読み込まれる。そのため、Dockerfileで `nginx.conf` 自体に1行足した
- **`otel_*` を1つでも書くと、`otel_exporter` が必須になる**: 最初は送り先の設定を `compose.otel.yaml` でだけマウントし、本体の `nginx.conf` には `otel_trace off`（静的ファイル用）と `otel_span_name` だけを書いた。すると、`compose.yaml` だけで起動したwebが `"otel_exporter" block is missing` で**起動しなかった**（終了コード1）。モジュールを読み込むだけなら問題ないことも切り分けで確かめた。このままだとday8のCIが落ちていた。送り先は常に書き、`otel_trace` に変数を渡して、オン・オフをファイルの差し替えで切り替える形にした。off の間は送らないので、送り先が存在しなくてもエラーは出ない（存在しないホストで on / off を比べて確認）
- **nginxは送り先が引けなくても起動する**: apiと同じく、送信の失敗は `[error] OTel export failure: errors resolving ...` が `error.log` に出るだけだった
- **トレースしないリクエストにも `trace_id` は付く**: `otel_trace off` の `/` でも、アクセスログの `trace_id` は埋まる（IDは発行するが送らない）。Tempoで引くと中身が空。「ログにtrace_idがある = Tempoにトレースがある」ではない
- **span名と属性名がapiとそろわない**: nginxの既定のspan名は、`location` の書き方そのまま（`/api/`、`^/[0-9A-Za-z]{6}$`）だった。`otel_span_name "$request_method /{code}"` のように、`$uri` を入れずに名前を付けた（コードごとに別の名前になると集計できない）。属性は、nginxが古いセマンティック規約（`http.method`・`http.status_code`）、apiのotelhttpが新しい規約（`http.request.method`・`http.response.status_code`）で、同じ意味でも名前が違う。ステップ5で両方をまとめて集計する時に効いてくる
- **api停止時の502は、トレースでは「子がいない」としか分からない**: apiを止めて `/api/links` を叩くと、トレースはwebのspan1本だけ（status=ERROR、`http.status_code=502`）で、apiのspanがない。「apiに届いていない」ことは分かるが、理由（`api could not be resolved (3: Host not found)`）はnginxの `error.log` にしかなく、その行にはtrace_idもrequest_idも付かない（`error_log` は書式を変えられない）。day9の課題は、トレースを入れても残った。ステップ6で、時刻とリクエストの行でつなぐ方法も含めて比べる
- 公式イメージの `error.log` は `/dev/stderr` へのリンクなので、コンテナの中で `grep ... /var/log/nginx/error.log` すると、ファイルの終わりが来ずに待ち続ける（day9で見た `access.log` → `/dev/stdout` と同じ）

## ステップ4: ログとトレースをつなぐ（2026-10-02）

GrafanaのTempo・Lokiのデータソースは、`grafana/otel-lgtm` の中で最初からつながっていた（`grafana/conf/provisioning/datasources/grafana-datasources.yaml`）。

- Tempo → Loki（`tracesToLogsV2`）: spanの `service.name` を使って `{service_name="api"} | trace_id = "<トレースID>"` で探す
- Loki → Tempo（`derivedFields`）: ログの `trace_id` からトレースへのリンクを張る

足りなかったのは「apiのログがLokiに入っていること」だけだった（day9のログは `docker logs` に出ているだけ）。そこで、slogの出力を2か所に分けた。

- [day6/api/logging.go](../day6/api/logging.go): `traceHandler` を追加。stdoutのJSONに `trace_id`・`span_id` を付ける。day9の `jq` での調べ方はそのまま使える
- [day6/api/otel.go](../day6/api/otel.go): `setupTracing` → `setupOTel` にし、ログもOTLP/HTTPで送るLoggerProviderを作る。slogからは `otelslog`（slog → OTelのブリッジ）のHandlerで渡す
- [day6/api/main.go](../day6/api/main.go): 送り先があれば、`slog.NewMultiHandler`（Go 1.26で追加）でstdoutとOTLPの両方に出す。`request_id` は外側の `contextHandler` で両方に付く
- [day6/api/otel_test.go](../day6/api/otel_test.go): リクエストのログ行に、そのspanと同じ `trace_id`・`span_id` が付くこと

確認した結果:

- `/api/links` のリクエストのログが、Lokiに `trace_id`・`span_id`・`request_id`・`severity_text` 付きで入った。Grafanaが使うのと同じクエリ（`{service_name="api"} | trace_id = "..."`）で引けた
- DBを止めて500を起こすと、原因のログ（`一覧の取得に失敗しました`）とリクエストのログの2行が、どちらも `severity_text=ERROR` で同じ `trace_id` になった

### 気づいたこと

- **trace_idを二重に入れない**: otelslogは、ログを書いた時のcontextからtrace_id・span_idを取り出し、ログの本来の欄（LogRecordのTraceId・SpanId）に入れる。stdout用の `traceHandler` をOTLP側にも重ねると、属性にも同じ値が入る。そのため、`traceHandler` はstdout側だけに付けた
- **OTel自身のエラーはstdoutだけに出す**: 送信の失敗を `slog.Error` で出すと、そのログもOTLPで送られる。LGTMが落ちていると、その送信もまた失敗してログになり、循環する。そこで `setupOTel` には、stdoutにだけ書くロガーを渡した。LGTMを止めて50秒見ると、送信失敗のログはトレース・ログ1件ずつだけで、増え続けなかった（応答は2〜31ms、`docker stop` は0.25秒）
- **エラーの欄の名前がstdoutとLokiで違う**: stdoutでは `"err":"failed to connect ..."` だが、Lokiでは `exception_message`・`exception_type`（`*pgconn.ConnectError`）になった。otelslogが、`error` 型の値をOTelの規約の名前に置き換えるため。Lokiで探す時は `err` ではなく `exception_message` で探す
- **nginxのログはLokiに入っていない**: Tempoでwebのspan（ルート）から「ログへ」移動すると、`{service_name="web"}` を探しに行くが、nginxはOTLPでログを送れないので何も出ない。apiのspanからなら出る。nginxのログをLokiに入れるには、`docker logs` を読んで送る仕組み（Collectorの `filelog` receiver、Grafana Alloyなど）が要る。ステップ7（Collector）の候補
- **ログのSDKはまだ安定版ではない**: トレースのSDKは v1.46.0 だが、ログのSDK（`sdk/log`・`otlploghttp`）は v0.22.0、`otelslog` は v0.20.1。v0系はAPIが変わる可能性がある。直接の依存は6つ → 10個（ログの3つと、`traceHandler` で使う `otel/trace`）、go.modの依存の行は29行 → 33行
- **Grafanaの画面での移動は試していない**: 確かめたのはLoki・TempoのAPIで同じクエリが通るところまで。画面のボタンで行き来できるかは、ステップ6で壊して調べる時に、Grafanaの画面で確かめる

### request_idとtrace_idの使い分け

トレースを無効にした構成（`compose.yaml` だけ）でも、nginxは `traceparent` をapiに渡していた。そのため、nginxとapiのログには同じ `trace_id` が出る（Tempoには送られない）。つまり、ログをつなぐだけなら、trace_idでもrequest_idの代わりになる。それでも、今回は**両方残す**ことにした。

| | request_id（day9） | trace_id（day10） |
|---|---|---|
| 発行元 | nginxの `$request_id` | nginxのOTelモジュール（`traceparent` で渡る） |
| 利用者から見えるか | レスポンスの `X-Request-ID` で返る（問い合わせの時に伝えてもらえる） | 返していない |
| OTelがなくても付くか | 付く（nginxだけで完結） | `-otel` イメージと `otel_*` の設定が必要 |
| 何とつながるか | ログ同士（`jq`・LokiのLogQL） | ログとトレース（Grafanaで行き来） |

1つにまとめるなら、nginxで `X-Request-ID` に `$otel_trace_id` を入れて返す方法がある。ただ、トレースのIDを外に見せてよいか、OTelをやめた時にIDの出どころが消えないか、を決めてからにする。今は「利用者に見せるのはrequest_id、内部で行き来するのはtrace_id」と分けておく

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
