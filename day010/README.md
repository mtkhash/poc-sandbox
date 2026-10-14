# day10: OpenTelemetry + LGTMスタック（day6にトレースを入れる）

day9でログにリクエストIDを付けた上に、**OpenTelemetry（OTel）** を入れて、トレース（1リクエストがどこで何msかかったか）・トレースとつながったログ・メトリクス（件数・エラーの割合・時間）を出し、Grafanaで見る。day9で残った「apiが止まった時の502をIDで追えない」が、トレースで埋まるかも確かめる。

コードは全部 [day006/](../day006/) にある（このディレクトリはREADMEだけ）。

## ステータス

完了（2026-10-08）

## 用語

| 用語 | 意味 |
|---|---|
| OpenTelemetry（OTel） | トレース・メトリクス・ログを出すための共通の決まりとライブラリ。送り先の製品に依存しない |
| OTLP | OTelのデータを送る形式。HTTP（4318番）とgRPC（4317番） |
| トレース / span | トレースは1リクエストの処理の全体。spanはその中の1区間（nginxの処理、INSERT 1回など）で、親子関係がある |
| trace_id / `traceparent` | トレースのID / 次のサービスに「このトレースの続き」と伝えるHTTPヘッダー |
| LGTM | Loki（ログ）・Grafana（画面）・Tempo（トレース）・Prometheus（メトリクス）。`grafana/otel-lgtm` はこれを1つにまとめた学習用のイメージ |
| RED | Rate（件数）・Errors（エラーの割合）・Duration（時間）。APIを見張る基本の3つ |
| 時系列 | メトリクスの保存の単位。ラベルの値の組み合わせが1つ違えば、別の時系列 |
| OTel Collector | OTelのデータを受け取り、加工し、別の場所へ送る中継役。部品は receiver（受け口）・processor（加工）・exporter（送り先）と、パイプラインをつなぐ connector |
| サンプリング（head / tail） | トレースを間引くこと。headは最初に決め、tailはトレースが出そろってから「エラーか」「遅いか」を見て決める |

## 全体像と準備

```
web（nginx）──OTLP（トレース）・syslog（ログ）──┐
 │ traceparent                                 ▼
api（Go）──────────────OTLP─────────────▶ collector ─┬▶ lgtm（Tempo・Loki・Prometheus・Grafana :3000）
 │                                                  └▶ jaeger（トレースだけ。:16686）
db
```

collector はステップ7で足した（それまでは lgtm に直接送っていた）。本体の [compose.yaml](../day006/compose.yaml) は変えず、[compose.otel.yaml](../day006/compose.otel.yaml) を重ねて起動する（重ねなければ今までどおり。day8のCIはこちら）。

```bash
cd day006
export COMPOSE_FILE=compose.yaml:compose.otel.yaml   # 毎回 -f で重ねる代わり（このターミナルだけ）
docker compose up -d --build --wait
open http://localhost:3000                           # Grafana（ログインなし）
```

`COMPOSE_FILE` なしで `docker compose up api` などをすると、apiがOTelの設定なしで作り直され、トレースが黙って止まる。

Grafanaでは、左メニューの **Explore**（Drilldown ではない）で、データソース（Tempo / Loki / Prometheus）を選び、**Code** に切り替えてクエリを打つ。trace_id はnginxのログから取れる: `docker compose logs --no-log-prefix web | grep '^{' | tail -1 | jq -r .trace_id`

## ステップ1: LGTMを立てる

アプリを使わずに、curlでspanを1件手で送って、Tempoで見えることを確かめた。出ない時に「アプリか、受け側か」を切り分けられる。

- **Grafanaは既定で、ログインなしの人にAdminの権限を与える**。ポートは必ず `127.0.0.1` に限る
- lgtm だけで約850 MiB のメモリを使う。データのボリュームはないので、作り直すと全部消える

## ステップ2: apiにトレースを入れる

[api/otel.go](../day006/api/otel.go) を足した。作成のリクエストのトレース:

```text
web  POST /api/          ← 一覧に出るのは一番上（nginx）のspan
api    POST /api/links
api      pool.acquire
api      INSERT          ← 準備（prepare）
api      INSERT          ← 実行
```

- `INSERT` の `db.query.text` は `$1` で、送ったURLは記録されない
- 送り先は環境変数（`OTEL_EXPORTER_OTLP_ENDPOINT`）。なければOTelを無効にするので、`go test` やCIでは何も送らない
- span名にルートを付けるには工夫が要った（`withRoute`）。何もしないと `GET`・`POST` だけになる
- LGTMが止まっていてもapiは遅くならない（spanをためて、裏でまとめて送る）
- 代わりに、直接の依存が1つ → 12個、イメージが10.5 MB → 19.5 MB。使っていないgRPCのライブラリまで入り、Trivyで脆弱性が見つかった

## ステップ3: nginxもつなぐ

nginxのOTelモジュールは `-otel` 付きのイメージ（`nginx:1.31-alpine-otel`）にしか入っていない。送るかどうかは `map` のファイル（on/off）を差し替えて切り替える（送り先の設定がないとnginxが起動しないため）。

apiを止めて502を起こすと、トレースは**webのspan1本だけ**（ERROR）で、アクセスログの `upstream_status` は空（apiに届いていない）。理由（`api could not be resolved`）は `error.log` にしかなく、その行には**trace_idもrequest_idも付かない**。**トレースで分かるのは「apiまで届いていない」まで**で、day9の課題は残った。

## ステップ4: ログとトレースをつなぐ

apiのログを、これまでどおりstdoutに出しつつLokiにも送り、`trace_id`・`span_id` を付けた（[logging.go](../day006/api/logging.go) の `traceHandler`）。

```
{service_name="api"} | trace_id = "<trace_id>"
{service_name="api"} | severity_text = "ERROR"
```

- Tempo ↔ Loki の行き来は、Grafanaに最初から設定されていた。足りなかったのは、apiのログをLokiに送ることだけ
- エラーの文言は、stdoutでは `err`、Lokiでは `exception_message`
- nginxはOTLPでログを送れないので、nginxのログはLokiに入っていない（→ ステップ7）
- request_id は利用者に見せる（`X-Request-ID`）、trace_id は内部でトレースとログを行き来する。両方残す

## ステップ5: メトリクス（ダッシュボードとアラート）

ダッシュボード [day6-red.json](../day006/otel/grafana/day6-red.json) と、アラート「api: 5xxの割合が5%超」（[alerting.yaml](../day006/otel/grafana/alerting.yaml)）を作った。

### アラートを鳴らす

負荷をかけ続けながらDBを止めた。

| 時刻 | 変化 | 5xxの割合 |
|---|---|---|
| 23:49:50 | Normal → Pending | 5.4% |
| 23:50:50 | Pending → Firing | 100% |
| 23:52:20 | Firing → Normal | 計算できない（負荷を止めて0件） |

- 割合は直近1分の平均なので、止めた直後は正常な分が残っていて、すぐには5%を超えない。超えてから1分続くとFiring（`for: 1m`）。**全体で約1分半**
- **Normalに戻った = 直った、とは限らない**。リクエストが0件になると割合が計算できず、Normalになった。利用者が来なくなっても正常に見える

### 外から送る値で、メトリクスを増やされない

Prometheusは、ラベルの値の組み合わせごとに別の時系列として保存し、種類が増えるほどメモリを使う。otelhttpは既定でHostヘッダーをラベル（`server_address`）にしていた。Hostヘッダーは誰でも好きな値を送れるので、ランダムな値を送り続けるだけで時系列を無限に増やせる（カーディナリティの爆発）。`WithServerName("api:8080")` で固定し、`Host: evil1.example` を送っても `api` の1種類のままになることを確かめた。ルートを `/{code}` のような決まった名前にするのも同じ理由。

## ステップ6: 壊して調べる

day9と同じ3通りで壊し、Grafanaで調べた。アラートの状態が変わった時刻は、Alerting → ルール → **History** タブで見る。

### DBを止める

| 時刻 | 出来事 | 5xxの割合 | アラート |
|---|---|---|---|
| 00:16:00ごろ | 止める | | |
| 00:16:20 | | 28% | Pending |
| 00:17:20 | | 100% | Firing |
| 00:19:00ごろ | 戻す | | |
| 00:20:00 | | 0% | Normal |

```text
web  GET /api/          ERROR  18ms
api    GET /api/links   ERROR  17ms
api      pool.acquire   ERROR  17ms
api        connect      ERROR  17ms   lookup db ... no such host
```

プールの接続は切れているので新しくつなぎに行き、名前が引けずに**すぐ**失敗した。`connect` のspanにエラーの文言が付いていて、**このパターンはトレースだけで原因まで分かる**。

### DBを固まらせる（`pause`）

```text
web  GET /api/          ERROR  5009ms
api    GET /api/links   ERROR  5009ms
api      pool.acquire   ERROR  5003ms    context deadline exceeded
api        connect      （エラーなし） 109093ms  ← 親より長い
```

- 待っていたのは**接続を手に入れる所**（`pool.acquire`）で、SQLまで届いていない。day9では「5秒かかった」までしか分からなかった
- apiは5秒で諦めるが、`connect` は裏でつなぎ続け、unpause されてから終わった
- **止めた時より鳴るのが遅い**: 負荷のループは1件ずつ順に送るので、1件が5秒待つと3.5件/秒 → 0.2件/秒に落ち、500がなかなか増えない
- 接続プール（上限8本）は張り付かなかった（使用中は0〜1本）。同時に来るのが常に1件だから。**負荷をかける側がサーバーと一緒に遅くなると、本当の混み具合は見えない**（実際の利用者は前の人を待たない）

### apiを止める

- **apiの5xxのアラートは鳴らなかった**（`Normal (NoData)`）。5xxの割合は、apiが自分で数えて送る件数から出すので、apiが止まると何も届かない。「リクエストがない時は鳴らさない」ための `noDataState: OK` が、apiが死んでいる時も黙らせた
- nginxのトレースから作るspan-metricsでは、webのエラーの割合が100%になっていた。そこで2つ目のルール「web: エラーの割合が5%超」を足すと、apiを止めて1分でPending、2分でFiringになった（`noDataState: Alerting` にすると、起動直後のリクエストがない間にも鳴るので使わなかった）
- 502ではなく504（60秒待ち）が2件あった。nginxは `resolver ... valid=10s` でapiのIPを10秒覚えていて、止めた直後はもういないIPに送って待ったと考えられる。**apiが止まっても、すぐ502が返るとは限らない**
- ルールのファイルを変えたら `docker compose restart lgtm`（データは消えない）

### day9のやり方（`jq`）と比べる

| | day9（ログ + jq） | day10（Grafana） |
|---|---|---|
| 原因の文言 | 分かるが、改行で1つのエラーが3行に割れ、関係ないエラーと混ざる | 分かる（spanにも付く） |
| どこで待ったか | 分からない | 分かる（`pool.acquire`） |
| いつ始まり、いつ戻ったか | 時刻を目で追う | グラフとアラートの履歴で一目 |
| apiが落ちた時の原因 | nginxのエラーログだけ | 同じ |
| 気づけるか | 人が見に行く | アラート（apiのメトリクスだけでは鳴らなかった） |
| 準備の費用 | なし | lgtm 約850 MiB、依存12個、イメージ +9 MB |

## ステップ7: OTel Collectorを間に挟む

[otel/collector.yaml](../day006/otel/collector.yaml)。イメージは `otel/opentelemetry-collector-contrib:0.162.0`、`jaegertracing/jaeger:2.22.0`。

```text
traces/spanmetrics: otlp ─▶ memory_limiter ─▶ spanmetrics（connector）─┐
traces:             otlp ─▶ memory_limiter ─▶ tail_sampling ─▶ batch ─▶ lgtm・jaeger
metrics:            otlp ・spanmetrics ◀──────────────────────────────┘ ─▶ batch ─▶ lgtm
logs:               otlp ・syslog ─▶ memory_limiter ─▶ batch ─▶ lgtm
```

設定を変えたら `docker compose restart collector` だけでよい（マウントしているだけ）。

### 7-1. 間に挟む・送り先を切り替える

- apiは、送り先の環境変数を `http://lgtm:4318` から `http://collector:4318` に変えるだけ。nginxは送り先が [nginx.conf](../day006/web/nginx.conf) に書かれていてイメージに焼き込まれているので、ビルドし直した。以後は collector に固定しておく
- トレースの `exporters` にJaegerを足すと、同じトレースがTempoとJaegerの両方に入った。Jaegerだけに変えると、新しいトレースはJaegerにだけ入った。**api・webのコンテナは作り直していない**。送り先の切り替えは、Collectorの設定と再起動だけで済む
- 切り替える時は、シグナル同士のつながりに注意する。トレースだけJaegerに移すと、ログはLokiのままなので、Grafanaでログからトレースに飛べない
- Collectorのイメージにはシェルも `wget` もなく、Composeのヘルスチェックを書けない
- Collectorは毎月のように版が上がり、部品の名前も変わる（`otlphttp` → `otlp_http` の警告）

### 7-2. nginxのログをLokiに入れる

nginxはOTelでログを送れないので、**syslog（UDP）** でcollectorに送り、`syslog` receiver でOTelのログにした。[otel-logs.conf](../day006/web/otel-logs.conf) を compose.otel.yaml の時だけマウントする（nginx.confの `include /etc/nginx/server.d/*.conf;`。ファイルがなくてもエラーにならない）。Collector側で、`service.name` を `web` にし、アクセスログのJSONから trace_id を取り出し、重大度をステータスコード（5xx → ERROR）と `[error]` から決める。

```text
nginx_access  ERROR  trace_id=efe49b2d…  {"time":"…07:06:10…","status":502,"upstream_status":"",…}
nginx_error   ERROR  -                   2026/10/08 07:06:10 [error] … api could not be resolved …
```

- **day9からの課題が半分埋まった**。502の原因の行が、同じ時刻の502のアクセスログと並び、アクセスログからトレースに飛べる。エラーログの行自体には、今もtrace_idは付かない
- 最初はLokiに何も入らなかった。nginx.confを変えたのに `--build` していなかった。`nginx -T` で実際に読まれている設定を見て気づいた
- 重大度をステータスから決めるだけでは、重大度の文字が「502」になった。`overwrite_text: true` で `ERROR` に直した
- `error_log` は、serverブロックに1つでも書くと、上の設定を引き継がない。stderr行きも書き直した
- syslogの送り先は、nginxの起動時に1回だけ名前を引く。collectorを作り直してIPが変わったら、webも再起動が要る（UDPなので、送れなくてもエラーにならない）

### 7-3. トレースを間引く（tail sampling）

エラーと1秒以上のトレースは全部残し、ほかは10%だけ残す。試す時だけ `sampling_percentage` を10にする（リポジトリの設定は100。10のままだと、ステップ1〜4の手順でトレースが見つからない）。

約70秒負荷を流し、途中で4秒だけDBを止めた。

| | 全体 | エラー | 割合 |
|---|---|---|---|
| apiのメトリクス（本当の値） | 500 | 29 | 5.8% |
| Collectorのspanmetrics（間引く前に数える） | 500 | 29 | **5.8%** |
| Tempoのspan-metrics（間引いた後） | 62 | 29 | **約47%** |

- **間引いた後のトレースから数えると、エラーの割合が膨らむ**（エラーは全部残り、正常なものは10%に減る）。本当は1%でも5%のアラートが鳴る
- **間引く前に数える**: Collectorの `spanmetrics` connector を、間引く前のパイプラインの出口に置いた。本当の値と1件単位で一致した。webのアラートとダッシュボードは、Collectorが作る `traces_span_metrics_*` に替えた（ラベルが `service_name`、時間がミリ秒、`collector_instance_id` が付く）
- tail sampling は、1つのトレースのspanが全部同じCollectorに届かないと選べない。複数台にするなら、trace_idで振り分ける前段（`loadbalancing` exporter）が要る
- Prometheusの `increase(...[100s])` は、窓の途中で新しくできた時系列の最初の値を数えないので、初めて出た500が数えられなかった。「終わりの値 − 始めの値（なければ0）」で数え直した
- 途中でMacがスリープし、負荷とメトリクスの時刻がずれた。時間を使う実験の間はスリープさせない

### 7-4. Collectorが落ちたら

応答時間の中央値は、Collectorありで2.2 ms、なしで1.6 ms。**リクエストは遅くならない**が、その間のデータは捨てられる（apiのログに `lookup collector ... no such host`、nginxのログはLokiに0件）。Collector自身のメトリクス（受け取った件数・送った件数・間引いた件数）もPrometheusに送り、`service.name: collector` にした（lgtmの中のCollectorと区別するため）。

## まとめ

| 道具 | 答えられること | 例 |
|---|---|---|
| ログ（day9） | 何が起きたか | `no such host`・`context deadline exceeded` |
| トレース | **どこで**時間がかかったか、失敗したか | DBが固まった時、待っていたのは `pool.acquire` |
| メトリクス | **いつから、どれくらい** | 5xxの割合が 28% → 100% → 0% |
| アラート | 人が見に行かなくても**気づける** | DBを止めて約1分半でFiring |

3つは trace_id でつながっていて、「アラート → ダッシュボード → トレース → ログ」とたどれる。

- **api停止時の502の理由は、トレースでは分からない**。nginxのエラーログをLokiに入れて同じ時刻のアクセスログと並べられるようにはなったが、つなぐのは時刻頼み
- **自分の調子を自分で報告させる見張りは、本人が落ちると黙る**。手前（nginx、本番ならロードバランサーや外からの死活監視）でも見張る
- **メトリクスのラベルに、外から送られる値を入れない**
- **トレースを間引くと、トレースから作るメトリクスがうそをつく**。間引く前に数える
- **Collectorを挟むと、送り先をCollectorの設定だけで変えられる**。代わりに、Collectorの設定はそれ自体が1つのプログラムで、見張る対象が1つ増える
- 費用: lgtm 約850 MiB、apiの直接の依存が1 → 12、イメージ 10.5 → 19.5 MB。依存が増えた分、脆弱性の対応（day7）も増えた

やらなかったこと: 並列の負荷（接続プールが張り付く様子）、アラートの通知先、クラウドへ（Collectorの送り先をCloud Trace / X-Rayに変えるだけで済むか）、Collectorの冗長化。

`grafana/otel-lgtm` は学習・開発用で、データの保存や冗長化はない。イメージは版を固定している（`latest` だと中身が知らないうちに変わる）。

## 後片付け

`docker compose down`（lgtmも消える。DBのデータは残る）、`unset COMPOSE_FILE`。
