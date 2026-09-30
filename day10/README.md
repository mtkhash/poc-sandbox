# day10: OpenTelemetry + LGTMスタック（day6にトレースを入れる）

day9でログをJSONにし、リクエストIDでweb → apiをつないだ。その上に**OpenTelemetry（OTel）でトレース・メトリクス・ログを出し、Grafanaの手元のLGTMスタックで見る**。day9でログだけでは追いきれなかった所（nginxの `error_log` にrequest_idが付かないので、api停止時の502を1本のIDでつなげられない）を、トレースでどこまで埋められるかを確かめる。

## ステータス

未着手（アイデアの記録のみ。2026-09-30）

## 進め方（案）

1. **LGTMを立てる**: `grafana/otel-lgtm`（Loki=ログ、Grafana=可視化、Tempo=トレース、Prometheus=メトリクスが1コンテナに入っている）をday6の `compose.yaml` に追加する。OTLPの受け口（4317/gRPC・4318/HTTP）とGrafana（3000）を `127.0.0.1` に限定して公開する。本体のComposeを汚したくなければ `compose.otel.yaml` に分けて `-f` で重ねる案も
2. **Go APIの計装**: OTel SDKを入れ、HTTPハンドラー（`otelhttp`）とpgx（`otelpgx` などのtracer）を計装して、api → DBのクエリを1本のトレースにする。送り先・サービス名は環境変数（`OTEL_EXPORTER_OTLP_ENDPOINT`・`OTEL_SERVICE_NAME`）で渡し、コードに書かない
3. **nginxもつなぐ**: nginxの公式イメージに入っているOTelモジュール（`ngx_otel_module`）で、web → apiもトレースに含める。`traceparent` ヘッダーでトレースの文脈がapiに渡ることを確認する
4. **ログとトレースをつなぐ**: slogのログに `trace_id`・`span_id` を載せ、GrafanaでTempoのトレースからLokiのログへ移動できるようにする。day9のrequest_idとtrace_idをどう使い分けるか（併用するか、置き換えるか）を整理する
5. **メトリクス**: リクエスト数・レイテンシ・エラー率（いわゆるRED）をPrometheusで見て、Grafanaのダッシュボードを1枚作る。できればアラートのルールも1つ
6. **壊して調べる（day9と同じ3パターン）**: DB停止・DBが固まる（`pause`）・api停止を起こし、day9の `jq` での調査とGrafanaでの調査を比べる。特にapi停止時の502がトレース上でどう見えるか
7. **OTel Collector（余裕があれば）**: アプリとLGTMの間にCollectorを挟み、アプリのコードを変えずに送り先を差し替えられること（例: デバッグ出力を増やす、別のバックエンドに二重送信）を確かめる
8. **まとめ**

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
