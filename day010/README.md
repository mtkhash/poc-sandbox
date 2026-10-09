# day10: OpenTelemetry + LGTMスタック（day6にトレースを入れる）

day9では、ログにリクエストIDを付けて web → api をつないだ。今回はその上に **OpenTelemetry（OTel）** を入れて、次の3つを出し、Grafanaの画面で見る。

- トレース: 1リクエストが、どこで何msかかったか
- ログ: トレースとつながったログ
- メトリクス: 件数・エラーの割合・かかった時間

day9で残った「apiが止まった時の502を、IDで追えない」問題が、トレースで埋まるかも確かめる。

コードはすべて [day006/](../day006/) に入っている（このディレクトリはREADMEだけ）。

## ステータス

完了（2026-10-08）。ステップ7（OTel Collector）まで完了。

## 先に結論

- **1リクエストが web → api → DB の1本のトレースになる**。どこで時間がかかったかが見える
- **それでも、api停止時の502の「理由」はトレースでは分からない**。分かるのは「apiまで届いていない」ことだけで、理由はnginxの `error.log` にしかない（day9の課題は残った）
- **ログにtrace_idを付けると、トレースとログを行き来できる**
- **メトリクスのラベルに、外から送られてくる値を入れてはいけない**。値の種類の数だけデータが増える
- **アラートは、障害から鳴るまで約1分半かかる**
- **apiが自分で送るメトリクスだけで見張ると、api自体が落ちた時に鳴らない**。手前のnginx側の数字でも見張る
- **障害を調べるのは、`jq` よりGrafanaの方がずっと楽**。ただし、api停止時の502の原因だけは、どちらでもnginxのエラーログを見るしかない
- **Collectorを間に挟むと、送り先はCollectorの設定だけで変えられる**。apiは環境変数1つ、nginxは送り先を書いた1行を変えるだけで、あとはapi・webを作り直さずにJaegerを足したり、Jaegerだけに切り替えたりできた
- **nginxのエラーログもLokiに入れられた**（syslog → Collector）。502の原因の行を、同じ時刻のアクセスログ（trace_id付き）と並べて見られる
- **トレースを間引くと、トレースから作ったメトリクスがうそをつく**。本当は5.8%のエラーの割合が、Tempoのspan-metricsでは約47%になった。間引く前にCollectorで数えれば一致する

## 用語メモ

| 用語 | 意味 |
|---|---|
| OpenTelemetry（OTel） | トレース・メトリクス・ログを出すための共通の決まりとライブラリ。送り先の製品に依存しない |
| OTLP | OTelのデータを送る形式。HTTP（4318番）とgRPC（4317番）がある |
| 計装 | アプリにOTelのコードを入れて、データを出せるようにすること |
| トレース / span | トレースは1リクエストの処理の全体。spanはその中の1区間（「nginxの処理」「INSERT 1回」など）で、親子関係がある |
| trace_id | トレースのID。同じリクエストのspanやログは、同じtrace_idを持つ |
| `traceparent` | 次のサービスに「このトレースの続きです」と伝えるHTTPヘッダー |
| LGTM | Loki（ログ）・Grafana（画面）・Tempo（トレース）・Prometheus（メトリクス）。`grafana/otel-lgtm` はこれらを1つのコンテナにまとめた学習用のイメージ |
| RED | Rate（件数）・Errors（エラーの割合）・Duration（かかった時間）。APIを見張る基本の3つ |
| 時系列 | メトリクスの保存の単位。ラベルの値の組み合わせが1つ違えば、別の時系列になる |
| Pending / Firing | アラートの状態。条件を満たすとPending（様子見）、それが続くとFiring（発報） |
| OTel Collector | OTelのデータを受け取り、加工して、別の場所へ送る中継役のプログラム。アプリと送り先の間に置く |
| receiver / processor / exporter | Collectorの部品。受け口 / 加工（まとめる・間引く・書き換える） / 送り先。パイプラインでこの順につなぐ |
| connector | あるパイプラインの出口と、別のパイプラインの入口を兼ねる部品。例: トレースを受けてメトリクスを出す `spanmetrics` |
| サンプリング（head / tail） | トレースを間引くこと。headは最初（アプリ側）に決め、tailはトレースが出そろってから「エラーか」「遅いか」を見て決める |
| syslog | ログを別のプロセスに送る昔からの形式。nginxはこれでログをネットワーク越しに送れる |

## 全体像

```
curl
 │
 ▼
web（nginx）──OTLP（トレース）・syslog（ログ）──┐
 │ traceparent                                 │
 ▼                                             ▼
api（Go）──────────────OTLP─────────────▶ collector ─┬▶ lgtm ─┬ Tempo（トレース）
 │                                                  │        ├ Loki（ログ）
 ▼                                                  │        ├ Prometheus（メトリクス）
db                                                  │        └ Grafana（localhost:3000 で全部見る）
                                                    └▶ jaeger（トレースだけ。localhost:16686）
```

collector はステップ7で足した。ステップ1〜6の間は、api・webは lgtm に直接送っていた。

本体の [compose.yaml](../day006/compose.yaml) は変えず、[compose.otel.yaml](../day006/compose.otel.yaml) を重ねて起動する。重ねなければ、LGTMなしで今までどおり動く（day8のCIはこちら）。

## 準備

```bash
cd day006
# 2つのファイルを毎回 -f で重ねる代わりに、環境変数で指定する（このターミナルだけ有効）
export COMPOSE_FILE=compose.yaml:compose.otel.yaml
docker compose up -d --build --wait   # 30秒ほど
open http://localhost:3000            # Grafana（ログインなし）
open http://localhost:16686           # Jaeger（ステップ7〜。ログインなし）
```

`COMPOSE_FILE` を付けずに `docker compose up api` などを打つと、apiがOTelの設定なしで作り直され、トレースが黙って止まる。

### Grafanaでクエリを打つ手順（以下のステップで共通）

1. 左メニューの **Explore** を開く（**Drilldown** の中の Traces・Logs ではない。Drilldownの Traces では、データソースにTempoしか選べない）
2. 左上のデータソースの選択欄で選ぶ。トレースは **Tempo**、ログは **Loki**、メトリクスは **Prometheus**
3. クエリ欄の右上の **Builder / Code** を **Code** に切り替える（Tempoの場合は、Query typeを **TraceQL** にする）
4. 入力欄にクエリを入れて、右上の **Run query** を押す
5. 何も出ない時は、右上の時間範囲（「Last 1 hour」など）を確認する

trace_idは、nginxのログから取れる:

```bash
docker compose logs --no-log-prefix web | grep '^{' | tail -1 | jq -r .trace_id
```

## ステップ1: LGTMを立てる

**試す**: アプリを使わずに、curlでspanを1件手で送る。

```bash
TID=$(openssl rand -hex 16); SID=$(openssl rand -hex 8); NOW=$(date +%s)000000000
curl -s -w '%{http_code}\n' localhost:4318/v1/traces -H 'Content-Type: application/json' -d "{\"resourceSpans\":[{\"resource\":{\"attributes\":[{\"key\":\"service.name\",\"value\":{\"stringValue\":\"by-hand\"}}]},\"scopeSpans\":[{\"spans\":[{\"traceId\":\"$TID\",\"spanId\":\"$SID\",\"name\":\"hello\",\"kind\":1,\"startTimeUnixNano\":\"$NOW\",\"endTimeUnixNano\":\"$NOW\"}]}]}]}"
echo $TID   # Explore → Tempo（TraceQL）の入力欄にこのIDを入れる
```

**見るところ**: `{"partialSuccess":{}}200` が返り（全部受け取った、の意味）、Tempoで `hello` というspanが見える。

**分かったこと**

- **Grafanaは既定で、ログインなしの人にAdmin権限を与える**。ポートは必ず `127.0.0.1` に限定する（[compose.otel.yaml](../day006/compose.otel.yaml) の `ports`）
- アプリの前にcurlで経路を確かめておくと、出ない時に「アプリ側か、受け側か」を切り分けられる
- lgtmのコンテナだけで約850MiBのメモリを使う
- データを保存するボリュームはないので、lgtmのコンテナを作り直すと、トレース・ログ・メトリクスはすべて消える

## ステップ2: apiにトレースを入れる

変更: [api/otel.go](../day006/api/otel.go)（新規）、[api/main.go](../day006/api/main.go)

**試す**

```bash
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' -d '{"url":"https://example.com"}'
```

Explore → Tempo で、そのトレースを開く。

**見るところ**

```text
web  POST /api/          ← 一覧の「Name」に出るのは一番上（nginx）のspan名
api    POST /api/links   ← apiのspanは、トレースを開いた2段目にある
api      pool.acquire
api      INSERT          ← 準備（prepare）
api      INSERT          ← 実行
```

- apiのspan名が、ルート付き（`POST /api/links`）になっている
- `INSERT` の `db.query.text` には `$1` が入っていて、送ったURLは記録されていない

**分かったこと**

- 送り先は環境変数（`OTEL_EXPORTER_OTLP_ENDPOINT`）で渡す。未設定ならOTelを無効にするので、`go test` やCIでは何も送らない
- span名にルートを付けるには工夫が要った（[otel.go](../day006/api/otel.go) の `withRoute`）。何もしないと `GET`・`POST` だけになり、どのAPIの話か分からない
- LGTMが止まっていても、apiは遅くならない（spanはためておいて、裏でまとめて送る）
- コストとして、直接の依存が1つ → 12個、イメージが10.5MB → 19.5MBに増えた。使っていないgRPCのライブラリまで入り、Trivyで脆弱性が見つかって上げることになった

## ステップ3: nginxもつなぐ

変更: [web/Dockerfile](../day006/web/Dockerfile)（`nginx:1.31-alpine-otel` に変更）、[web/nginx.conf](../day006/web/nginx.conf)、[web/otel-trace-on.conf](../day006/web/otel-trace-on.conf)・[otel-trace-off.conf](../day006/web/otel-trace-off.conf)

**試す**: apiを止めて502を起こす。

```bash
docker compose stop api
curl -s -o /dev/null -w '%{http_code}\n' localhost:8080/api/links   # 502
docker compose logs --no-log-prefix web | tail -2
docker compose start api
```

502の行の `trace_id` を、Explore → Tempo に入れる。

**見るところ**

- トレースは **webのspan1本だけ**（status=ERROR）で、apiのspanがない
- アクセスログでは、`upstream_status` が空（apiに一度も届いていない）
- 理由（`api could not be resolved`）は `error.log` の行にしかない。その行には **trace_idもrequest_idも付かない**

**分かったこと**

- **トレースで分かるのは「apiまで届いていない」まで**。理由はnginxのエラーログを時刻で探すしかない。day9の課題は残った
- nginxのOTelモジュールは、`-otel` 付きのイメージにしか入っていない
- トレースを送るかどうかは、`map` のファイル（on / off）を差し替えて切り替える。nginxは、送り先の設定がないと起動しないため
- `docker compose start api` は、`depends_on` にあるdb・lgtmも一緒に起こす

## ステップ4: ログとトレースをつなぐ

変更: [api/logging.go](../day006/api/logging.go)（`traceHandler`）、[api/otel.go](../day006/api/otel.go)、[api/main.go](../day006/api/main.go)。apiのログを、これまでどおりstdoutに出しつつ、Lokiにも送るようにした。

**試す**

1. Explore → **Loki**（Code）で、ステップ2・3のtrace_idのログを探す
   ```
   {service_name="api"} | trace_id = "<trace_id>"
   ```
2. DBを止めて500を起こし、エラーのログを探す
   ```bash
   docker compose stop db
   curl -s localhost:8080/api/links; echo
   docker compose start db
   ```
   ```
   {service_name="api"} | severity_text = "ERROR"
   ```

**見るところ**

- ログに `trace_id`・`span_id`・`request_id` が付いている
- エラーの文言は、stdoutでは `err` だが、Lokiでは `exception_message` という名前になっている

**分かったこと**

- Grafanaの中では、Tempo ↔ Lokiのつなぎが最初から設定されていた。足りなかったのは「apiのログをLokiに送ること」だけ
- **nginxのログはLokiに入っていない**（nginxはOTLPでログを送れない）
- request_idとtrace_idは両方残す。利用者に見せる（レスポンスの `X-Request-ID` で返す）のがrequest_id、内部でトレースとログを行き来するのがtrace_id

## ステップ5: メトリクス（ダッシュボードとアラート）

変更: [api/otel.go](../day006/api/otel.go)・[api/main.go](../day006/api/main.go)、[otel/grafana/day6-red.json](../day006/otel/grafana/day6-red.json)（ダッシュボード）、[otel/grafana/alerting.yaml](../day006/otel/grafana/alerting.yaml)（アラート「api: 5xxの割合が5%超」）

### 5-1. アラートを鳴らす

**試す**: 別のターミナルで負荷をかけ続けながら、DBを止める。

```bash
# 別のターミナル
while true; do curl -s -o /dev/null localhost:8080/api/links; curl -s -o /dev/null localhost:8080/zzzzzz; sleep 0.5; done
```

```bash
docker compose stop db
# Grafana → Alerting → Alert rules → day6 →「api: 5xxの割合が5%超」の状態を見る
# Firingになったら
docker compose start db
```

**見るところ**: 状態が Normal → Pending → Firing と変わる。ダッシュボード（Dashboards → day6 → 「day6 URL短縮: RED」）では、DBを止めた間だけ500が出ている。

キャッチアップ（2026-10-07）での状態の履歴:

| 時刻 | 変化 | 5xxの割合 |
|---|---|---|
| 23:49:50 | Normal → Pending | 5.4% |
| 23:50:50 | Pending → Firing | 100% |
| 23:52:20 | Firing → Normal | 計算できない（負荷を止めたので、リクエストが0件） |

**分かったこと**

- 割合は「直近1分の平均」なので、DBを止めた直後は正常な分が残っていて、すぐには5%を超えない
- 5%を超えてから1分続くとFiringになる（ルールの `for: 1m`）。DBを止めてから鳴るまで、全体で約1分半
- **Normalに戻った ＝ 直った、とは限らない**。今回は負荷を止めたのでリクエストが0件になり、割合が計算できずにNormalになった。利用者が来なくなっても「正常」に見える
- 負荷をかけずに500を1回起こすだけでも、「1件中1件 ＝ 100%」でPendingになる

### 5-2. 外から送る値で、メトリクスを増やされない

**試す**

```bash
for i in 1 2 3; do curl -s -o /dev/null -H "Host: evil$i.example" localhost:8080/api/links; done
```

10秒ほど待ってから、Explore → **Prometheus**（Code）で次を実行する。

```
count by (server_address) (http_server_request_duration_seconds_count)
```

**見るところ**: `server_address` が `api` の1行だけ。`evil1.example` などは出ない。数字（4など）は、`api` の時系列の本数（メソッド × ルート × ステータスの組み合わせ）。

**分かったこと**

- Prometheusは、ラベルの値の組み合わせごとに別の時系列として保存する。種類が増えるほどメモリを使う
- otelhttpは、既定でHostヘッダーをラベル（`server_address`）にしていた。Hostヘッダーは誰でも好きな値を送れるので、ランダムな値を送り続けるだけで、時系列を無限に増やせてしまう（カーディナリティ爆発）
- `WithServerName("api:8080")`（[main.go](../day006/api/main.go)）で固定した
- ルートを `/{code}` のような決まった名前にするのも同じ理由。実際のコードを入れると、短縮URLの数だけ時系列が増える

## ステップ6: 壊して調べる（2026-10-08）

day9と同じ3通りの壊し方で障害を起こし、Grafanaで調べた。最後に、day9の `jq` でも調べて比べた。

**準備**: 別のターミナルで負荷を流し続け、Grafanaでダッシュボード「day6 URL短縮: RED」を開いておく。パターンごとに、戻したら `docker compose ps` で全部が `healthy` になるのを待ってから次に進む。

```bash
while true; do curl -s -o /dev/null localhost:8080/api/links; curl -s -o /dev/null localhost:8080/zzzzzz; sleep 0.5; done
```

アラートの状態が変わった時刻は、Alerting → Alert rules → ルール名 → **History** タブで見る（ダッシュボードのグラフには出ない）。ターミナルで見る場合:

```bash
curl -s "localhost:3000/api/v1/rules/history?ruleUID=day6-5xx-ratio&from=$(( $(date +%s) - 7200 ))&to=$(date +%s)" \
  | jq -r '.data.values as $v | range(0; ($v[0]|length)) | "\($v[0][.] / 1000000 | localtime | strftime("%H:%M:%S"))  \($v[2][.]) → \($v[3][.])"' | sort
```

（`Alerting` がFiringのこと。webのルールは `ruleUID=day6-web-error-ratio`）

### 6-1. DBを止める（`docker compose stop db`）

| 時刻 | 出来事 | 5xxの割合 | アラート |
|---|---|---|---|
| 00:16:00ごろ | DBを止める | | |
| 00:16:20 | | 28% | Pending |
| 00:17:20 | | 100% | Firing |
| 00:19:00ごろ | DBを戻す | | |
| 00:19:20〜40 | | 66% → 26% | Firing |
| 00:20:00 | | 0% | Normal |

500のトレース（Explore → Tempo、TraceQL `{ status = error }`）:

```text
web  GET /api/          ERROR  18ms
api    GET /api/links   ERROR  17ms
api      pool.acquire   ERROR  17ms
api        connect      ERROR  17ms   lookup db ... no such host
```

- プールの接続は切れているので、新しくつなぎに行き（`connect`）、名前が引けずに**すぐ（17ms）**失敗した。SQLのspanはそもそもできない
- `connect` のspanに、エラーの文言（`exception.message`）が付いている。**このパターンは、トレースだけで原因まで分かる**
- 負荷の `/zzzzzz` も、コードを引くのにDBが要るので、404ではなく500になる。そのため割合は100%になる

### 6-2. DBを固まらせる（`docker compose pause db`）

| 時刻 | 出来事 | 5xxの割合 | 件数/秒 | アラート |
|---|---|---|---|---|
| 00:26:30ごろ | pause | 0% | 3.5 | |
| 00:27:20 | | 11% | ↓ | Pending |
| 00:28:20 | | 100% | 0.2 | Firing |
| 00:28:45ごろ | unpause | | | |
| 00:29:20 | | 4% | ↑ | Normal |

```text
web  GET /api/          ERROR  5009ms
api    GET /api/links   ERROR  5009ms
api      pool.acquire   ERROR  5003ms    context deadline exceeded
api        connect      （エラーなし） 109093ms  ← 親より長い
```

- 待っていたのは**接続を手に入れるところ**（`pool.acquire`）で、SQLまで届いていない。day9では「5秒かかった」までしか分からなかった
- apiのタイムアウト（5秒）で、リクエストは諦める。それでも `connect` は裏でつなぎ続け、unpauseされてから終わった
- **DBを止めた時より鳴るのが遅い**。負荷のループは1件ずつ順に送るので、1件が5秒待つと、件数が3.5件/秒 → 0.2件/秒に落ちる。500が少しずつしか増えず、割合がなかなか5%を超えない
- **予想が外れた: 接続プール（上限8本）は張り付かなかった**（使用中は0〜1本）。同時に来るリクエストが常に1件だから。負荷をかける側がサーバーと一緒に遅くなると、本当の混み具合は見えない（実際の利用者は、前の人の返事を待たない）

### 6-3. apiを止める（`docker compose stop api`）

- **apiの5xxのアラートは鳴らなかった**（`Normal (NoData)` のまま）。5xxの割合はapiが自分で数えて送る件数から計算するので、apiが止まると何も届かない。ステップ5で「リクエストがない時は鳴らさない」ために付けた `noDataState: OK` が、「apiが死んでいる時」も静かにした
- 一方、nginxのトレースから作るspan-metricsでは、webのERRORの割合が100%になっていた
- そこで、[otel/grafana/alerting.yaml](../day006/otel/grafana/alerting.yaml) に2つ目のルール「web: エラーの割合が5%超（span-metrics）」を足した。apiを止めると、**00:39:30にPending、00:40:30にFiring**になった（apiのルールは変化なし）
- `noDataState` を `Alerting` にする方法は使わなかった。apiの起動直後（まだリクエストが1件もない間）にも鳴ってしまうため
- トレースは、webのspan1本だけ（ステップ3と同じ）。原因はnginxのエラーログにしかない
- **思わぬ発見: 502ではなく504（60秒待ち）が2件あった**。nginxは `resolver ... valid=10s` でapiのIPを10秒覚えているので、止めた直後はもう存在しないIPに送り、返事がないまま既定のタイムアウト（60秒）まで待ったと考えられる（2件目の原因は追っていない）。apiが止まっても、すぐ502が返るとは限らない

ルールのファイルを変えたら、Grafanaに読み直させるため `docker compose restart lgtm` する（作り直しではないので、データは消えない）。読み直しのAPIは、ログインなしのユーザーには権限がなかった。

### 6-4. day9のやり方（`jq`）と比べる

```bash
docker compose logs --no-color --no-log-prefix api > api.log
docker compose logs --no-color --no-log-prefix web | grep '^{' > web.log
jq -r 'select(.level=="ERROR" and .msg!="request") | .err' api.log | sort | uniq -c
jq -r .status web.log | sort | uniq -c
```

jqの結果が見にくかった理由:

- エラーの文言に改行が入っていて、同じエラー（586件）が3行に割れた
- 関係ないエラー（lgtmを再起動した間のOTelの送信失敗、DBを止めた瞬間の `FATAL` など）が混ざる
- 件数は分かっても、いつ始まっていつ終わったかが分からない

| | day9（ログ + jq） | day10（Grafana） |
|---|---|---|
| 原因の文言 | 分かるが、改行で割れ、関係ないエラーと混ざる | 分かる（トレースのspanにも付く） |
| どこで待ったか | 分からない | 分かる（`pool.acquire`） |
| いつ始まり、いつ戻ったか | 時刻を目で追う | グラフとアラートの履歴で一目 |
| apiが落ちた時の原因 | nginxのエラーログだけ | 同じ（トレースは「届いていない」まで） |
| 気づけるか | 人が見に行く必要がある | アラート（ただし、apiのメトリクスだけでは鳴らなかった） |
| 準備のコスト | なし | lgtm（約850MiB）、依存12個、イメージ+9MB |

## ステップ7: OTel Collectorを間に挟む（2026-10-08）

ステップ6までは、api・webが lgtm に直接送っていた。間に自前の **OTel Collector** を置き、次の4つを確かめた。

- アプリを変えずに送り先を変えられるか
- nginxのログをLokiに入れられるか
- トレースを間引けるか
- Collectorが落ちたらどうなるか

変更: [otel/collector.yaml](../day006/otel/collector.yaml)（新規）、[compose.otel.yaml](../day006/compose.otel.yaml)、[web/nginx.conf](../day006/web/nginx.conf)、[web/otel-logs.conf](../day006/web/otel-logs.conf)（新規）、[otel/grafana/alerting.yaml](../day006/otel/grafana/alerting.yaml)、[otel/grafana/day6-red.json](../day006/otel/grafana/day6-red.json)

使ったイメージ: `otel/opentelemetry-collector-contrib:0.162.0`、`jaegertracing/jaeger:2.22.0`

Collectorの設定は、部品を定義してから、`service.pipelines` でシグナル（トレース・メトリクス・ログ）ごとにつなぐ。最終的な形:

```text
traces/spanmetrics: otlp ─▶ memory_limiter ─▶ spanmetrics（connector）─┐
traces:             otlp ─▶ memory_limiter ─▶ tail_sampling ─▶ batch ─▶ lgtm・jaeger
metrics:            otlp ・spanmetrics ◀──────────────────────────────┘ ─▶ batch ─▶ lgtm
logs:               otlp ・syslog ─▶ memory_limiter ─▶ batch ─▶ lgtm
```

**Collectorの設定を変えた時**は `docker compose restart collector` だけで反映される（設定ファイルはマウントしているだけなので、作り直しは要らない）。

### 7-1. 間に挟む

- apiは、送り先の環境変数を `http://lgtm:4318` から `http://collector:4318` に変えるだけで済んだ
- nginxは、送り先が [nginx.conf](../day006/web/nginx.conf) に直接書いてあり、しかもイメージに焼き込まれている。そのため **`collector:4317` に書き換えてビルドし直す必要があった**。以後は「最終的な送り先」ではなく、collectorに固定しておく
- ホストに出していた4317・4318番は、lgtmからcollectorに移した
- 経路は「api/web → 自前のcollector → lgtmの中のCollector → Tempoなど」になった。lgtmのイメージにも最初からCollectorが入っている
- Collectorのイメージには、シェルも `wget` も入っていない。そのため、Composeの `healthcheck` が書けず、依存は「起動した」までしか待てない

**見るところ**: Collectorのログ（`debug` exporter）に件数が出て、Grafanaではステップ6までと同じように、トレース・ログ・メトリクスが見える。

### 7-2. 送り先を増やす・切り替える（Jaeger）

**試す**

1. [collector.yaml](../day006/otel/collector.yaml) のトレースの `exporters` に `otlp_grpc/jaeger` を足す（lgtmと両方に送る）
2. 次に、`exporters: [otlp_grpc/jaeger, debug]`（Jaegerだけ）に変えて `docker compose restart collector`

**見るところ**

- 1では、同じtrace_idのトレースがTempoとJaeger（localhost:16686）の両方に入る
- 2では、新しいトレースはJaegerにだけ入り、Tempoでは404になる。**api・webのコンテナは作り直していない**（`docker compose ps` の経過時間がそのまま）

**分かったこと**

- 送り先の切り替えは、Collectorの設定と再起動だけで済む。アプリ側（SDKの設定、nginxのイメージ）には触らない
- **切り替える時は、シグナル同士のつながりに注意する**。トレースだけJaegerに移すと、ログは引き続きLokiに入るので、Grafanaでログからトレースに飛んでも見つからない
- Jaeger v2は、それ自体がOTel Collectorをもとに作られていて、OTLPをそのまま受けられる
- 最初はCollectorの定義（`depends_on`）も一緒に変えたので、Composeがapi・webまで作り直した。設定ファイルだけを変える時は `restart collector` にする
- Collectorのログに「`otlphttp` は古い名前なので `otlp_http` を使って」という警告が出た（`otlp` も `otlp_grpc` に）。Collectorは毎月のように版が上がり、名前も変わる

### 7-3. nginxのログをLokiに入れる

nginxのOTelモジュールはトレースしか送れない。そこで、ログは **syslog（UDP）** でcollectorに送り、Collectorの `syslog` receiverでOTelのログに変換した。

- [otel-logs.conf](../day006/web/otel-logs.conf) で `access_log` と `error_log` の送り先にsyslogを足し、compose.otel.yamlの時だけマウントする（nginx.confの `include /etc/nginx/server.d/*.conf;` で読み込む）
- compose.yamlだけの時（day8のCI）はファイルがないので、今までどおり動く。ワイルドカードの `include` は、ファイルがなくてもエラーにならない
- Collector側では、受け取った行を次のように整える（[collector.yaml](../day006/otel/collector.yaml) の `operators`）
  - `service.name` を `web` にする（Lokiのラベル `service_name="web"`）
  - アクセスログはJSONを展開し、`trace_id`・`span_id` をOTelのログの trace_id・span_id にする。重大度はステータスコードから決める（5xx → ERROR、4xx → WARN）
  - エラーログは、行の中の `[error]` から重大度を取る

**試す**: ステップ3と同じく、apiを止めて502を起こす（止めた直後は504になることがあるので、10秒以上待ってからcurlする）。

```
{service_name="web"}
```

**見るところ**

```text
nginx_access  ERROR  trace_id=efe49b2d…  {"time":"…07:06:10…","status":502,"upstream_status":"",…}
nginx_error   ERROR  -                   2026/10/08 07:06:10 [error] 40#40: *9 api could not be resolved (3: Host not found), …
```

**分かったこと**

- **day9からの課題が、半分埋まった**。502の原因の行（`api could not be resolved`）が、Grafanaで同じ時刻の502のアクセスログと並ぶ。アクセスログにはtrace_idがあるので、トレースにも飛べる。ただし、エラーログの行自体には、今でもtrace_idは付かない
- 最初はLokiに何も入らなかった。原因は、nginx.confを変えたのに `--build` していなかったこと（nginx.confはイメージにCOPYしている）。`docker exec day6-web-1 nginx -T` で、実際に読み込まれている設定を見て気づいた
- 重大度を `status` から決めるだけでは、重大度の文字列に「502」が入り、Lokiの `detected_level` も502になった。`overwrite_text: true` で `ERROR` に直した
- `error_log` は、serverブロックに1つでも書くと、上（main）の設定を引き継がなくなる。そのため、stderr行きも書き直した
- syslogの送り先は、nginxの起動時に1回だけ名前解決される。collectorを作り直してIPが変わったら、webも再起動が必要（UDPなので、送れなくてもエラーにならない）。ステップ5のapiの `resolver` の話と同じ

### 7-4. トレースを間引く（tail sampling）

`tail_sampling` で、エラーのトレース・1秒以上かかったトレースは全部残し、それ以外は10%だけ残すようにした。

**この節を試す時だけ**、[collector.yaml](../day006/otel/collector.yaml) の `others` の `sampling_percentage` を `100` から `10` にして、`docker compose restart collector` する。普段（リポジトリの設定）は100で、何も間引かない。10のままだと、ステップ1〜4の手順で正常なトレースの9割がTempoに入らず、見つからなくなるため。試し終わったら100に戻す。

**予想**: webのアラート（ステップ6-3で足した）は、Tempoがトレースから作るspan-metricsで計算している。Tempoに届くのは間引いた後のトレースなので、エラーの割合が大きく出るはず。

**試す**: 約70秒負荷を流し、途中で4秒だけDBを止めて500を混ぜる。その後、apiが自分で数えた件数（本当の値）と比べる。

**見るところ**: 間引くだけの時

| | 全体 | エラー | 割合 |
|---|---|---|---|
| apiのメトリクス（本当の値） | 529 | 32 | 6.0% |
| Tempoのspan-metrics（間引いた後） | 83 | 32 | **38.6%** |

もう1回（Collectorの `spanmetrics` connectorを足した後）:

| | 全体 | エラー | 割合 |
|---|---|---|---|
| apiのメトリクス（本当の値） | 500 | 29 | 5.8% |
| Collectorのspanmetrics（間引く前） | 500 | 29 | **5.8%** |
| Tempoのspan-metrics（間引いた後） | 62 | 29 | **約47%** |

**分かったこと**

- **予想どおり、割合が6倍以上に膨らんだ**。エラーは全部残り、正常なものは10%に減るため。これでは、本当は1%程度でも5%のアラートが鳴ってしまう
- 対策は、**間引く前に数える**こと。Collectorの `spanmetrics` connectorを、間引く前のパイプライン（`traces/spanmetrics`）の出口に置き、メトリクスのパイプラインに流した。本当の値と1件単位で一致した
- webのアラートとダッシュボードのspan-metricsのパネルは、Collectorが作る `traces_span_metrics_*` に替えた。Tempo版との違いは次の3つ
  - ラベルが `service` ではなく `service_name`
  - かかった時間の単位がミリ秒
  - `collector_instance_id` が付き、Collectorを再起動するたびに値が変わる（`sum` で合わせる）
- tail samplingは、1つのトレースのspanが全部同じCollectorに届かないと正しく選べない。Collectorを複数台にするなら、trace_idで振り分ける前段（`loadbalancing` exporter）が要る
- **集計の落とし穴（Prometheus）**: 最初は `increase(...[100s])` で数えたら、本当の5xxが約1件になった。窓の途中で新しくできた時系列（DBを止めて初めて出た500）の、最初の値を数えないため。「終わりの値 − 始めの値（なければ0）」で数え直した
- **実験の落とし穴**: 途中でMacがスリープし、負荷のループとメトリクスの時刻がずれて、数字がめちゃくちゃになった。時間を使う実験の間は、スリープさせない（`caffeinate` でもふたを閉じると止まる）

### 7-5. Collectorが落ちたら

**試す**

```bash
docker compose stop collector
# リクエストを送って応答時間を測る、apiのログを見る
docker compose start collector
```

**見るところ**

| | 応答時間の中央値 | 最大 |
|---|---|---|
| Collectorあり | 2.2ms | 30.8ms |
| Collectorなし | 1.6ms | 3.0ms |

- apiのログに `OpenTelemetryのエラー`（`lookup collector ... no such host`）が出る
- 止めていた間のnginxのアクセスログは、Lokiに0件。戻した後のものは入る

**分かったこと**

- Collectorが落ちても、**リクエストは遅くならない**（ステップ2でlgtmを止めた時と同じ）。そのかわり、その間のデータは捨てられる。apiのSDKがためておける量にも上限がある
- nginxのsyslogはUDPなので、送れなくても何も言わずに捨てる。`stop` → `start` ではcollectorのIPが変わらなかったので、nginxを再起動しなくても届いた
- Collector自身のメトリクス（受け取った件数、送った件数、間引いた件数など）を、lgtmのPrometheusに送るようにした（`service.telemetry`）

```
sum by (exporter) (otelcol_exporter_sent_spans_total{service_name="collector"})
sum by (policy, sampled) (otelcol_processor_tail_sampling_count_traces_sampled_total{service_name="collector"})
```

- lgtmの中のCollectorも、同じPrometheusに `service_name="otelcol-contrib"` で送っていて、区別がつかなかった。そこで、自前の方は `service.name: collector` にした

## 後片付け

```bash
rm -f api.log web.log
docker compose down     # lgtmも消える（DBのデータは残る）
unset COMPOSE_FILE
```

## まとめ

### day9（ログ）に何が足されたか

| 道具 | 答えられること | 例（ステップ6） |
|---|---|---|
| ログ（day9） | 何が起きたか（エラーの文言） | `no such host`・`context deadline exceeded` |
| トレース | **どこで**時間がかかったか、どこで失敗したか | DBが固まった時、待っていたのは `pool.acquire` |
| メトリクス | **いつから、どれくらい**起きているか | 5xxの割合が28% → 100% → 0% |
| アラート | 人が見に行かなくても**気づける** | DBを止めて約1分半でFiring |

3つはtrace_idでつながっているので、「アラート → ダッシュボード → トレース → ログ」の順にたどれる。

### 残ったこと

- **api停止時の502の原因**は、トレースを入れても分からなかった。ステップ7で、nginxのエラーログをLokiに入れて同じ時刻のアクセスログと並べられるようにはなったが、エラーログの行にはtrace_idが付かないので、つなぐのは時刻頼み
- **見張り方の穴**: 自分の調子を自分で報告させる見張り（apiのメトリクス）は、本人が落ちると黙る。手前（nginx、本番ならロードバランサーや外からの死活監視）でも見張る必要がある
- **コスト**: lgtmだけで約850MiB、apiの直接の依存が1つ → 12個、イメージが10.5MB → 19.5MB。依存が増えた分、脆弱性の対応（day7）も増えた。ステップ7でcollectorとjaegerのコンテナも増えた
- **Collectorの設定は、それ自体が1つのプログラム**。部品の名前が版ごとに変わり、間引くとメトリクスがずれるなど、気を付けることが多い。送り先を差し替えやすくなる代わりに、見張る対象が1つ増える

### 今回やらなかったこと

- **並列の負荷**: 負荷のループが1本だけだったので、DBが固まった時に接続プールが張り付く様子は見られなかった
- **通知**: アラートは状態を見るだけで、通知先（メール・Slackなど）は設定していない
- **クラウドに持っていく**: day5のCloud Run / Fargateで、Collectorの送り先をCloud Trace / X-Rayに変えるだけで済むか（ステップ7で、アプリ側は変えなくてよいことは確かめた）
- **Collectorの冗長化**: 複数台にした時の、trace_idでの振り分け（`loadbalancing` exporter）

## メモ

- `grafana/otel-lgtm` は学習・開発用で、本番向けではない（データの保存や冗長化はない）
- イメージは `grafana/otel-lgtm:0.34.0`・`otel/opentelemetry-collector-contrib:0.162.0`・`jaegertracing/jaeger:2.22.0` に固定（`latest` だと中のバージョンが知らないうちに変わる）
