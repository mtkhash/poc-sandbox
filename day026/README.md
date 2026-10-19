# day26: トレースでつなぐ（day25 の SNS に OpenTelemetry）

day25 の SNS（ブラウザ → Next.js の BFF → Go の API → PostgreSQL）に OpenTelemetry を入れ、1回の表示が Next.js と Go をまたぐ様子を1本のトレースで見る。アイデアメモの「主軸の構成の論点」に残した「追いかけ方」。day25 で数字だけで確かめたこと（往復の段の数・Suspense・401 の後の更新・Go からの知らせ・問い合わせ番号）を、トレースで見直す。day10（day6 の Go と nginx に OTel・LGTM）の続き。

## ステータス

進行中

## 位置づけ

- 土台は [day025](../day025/README.md) の複製（day25 は完了なので触らない）。Compose のプロジェクト名だけ `day26` に変え、ポートは day25 と同じ（Next.js 8100・Go 8101・PostgreSQL 5436）。JWT の発行者・画面の題名などの `day25` の名前は、複製のまま残している
- 見る道具は day10 と同じ `grafana/otel-lgtm`（Grafana・Tempo・Loki・Prometheus を1つにまとめた学習用のイメージ。Grafana はホストの 3000番）
- 起動: `docker compose --profile web up -d --build`（day25 と同じ。web は profile `web`）

## 進め方

1=LGTM を足し、Go に計装（HTTP の入口・pgx の SQL）、2=Next.js に計装（`instrumentation.ts`）と `traceparent` の受け渡し、3=day25 の結果をトレースで見直す、4=ログとトレースをつなぐ、5=載せてはいけないもの・サンプリング、6=まとめ

## ステップ1: LGTM と Go の計装

Compose に `lgtm`（`grafana/otel-lgtm:0.35.0`。Grafana 3000・OTLP 4318・Tempo の API 3200、どれも `127.0.0.1`）を足し、Go に [api/otel.go](api/otel.go) を足した。作りは day10 と同じ: `otelhttp` をいちばん外側、pgx に `otelpgx.NewTracer()`、送り先は `OTEL_EXPORTER_OTLP_ENDPOINT`（空なら無効）。スパンの名前にルートを付ける `withRoute` は、生成したルーティングの `Middlewares`（mux の内側でルートごとに動く）に渡した。

トレースは [e2e/trace.mjs](e2e/trace.mjs) で木の形に出す（`node e2e/trace.mjs '{name="GET /timeline"}'`。列は始まり・長さ ms）。Tempo の検索は `start`・`end` を付けないと空が返り、送ってから検索に出るまで 5〜10 秒かかる。

```text
   0.0   2.7  GET /timeline          200
   0.3   0.0    pool.acquire
   0.3   2.3    SELECT               rows_affected=21（limit+1）
   0.3   1.2      SELECT             prepare（その接続で初めての時だけ）
```

- `db.query.text` は `$1` のままで、値は載らない（day10 と同じ）。同じ接続の2回目からは prepare の子が消える（pgx が文を作り置く）
- トークンなしの `/timeline`（401）はスパンの名前が `GET` だけ。kin-openapi の検証が mux より前で断るので、ルートが決まっていない
- `POST /tokens`（108 ms）は、SELECT の後 75 ms ほど子のスパンがない。bcrypt の時間で、計装していない区間は空白になる
- 直接の依存 7 → 13、イメージ 22.4 MB。day10 と同じく使わない gRPC のライブラリまで入る

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Next.js から Go への `fetch` で `traceparent` が自動で渡り、Next.js と Go のスパンが1本につながるか。つながらなければ何が要るか | |
| Go の1リクエストの中で、SQL がどう並ぶか（pgx の計装） | |
| day25 ステップ4の「41段の N+1」と「JOIN の1段」が、トレースの図でどう見えるか | |
| Suspense で先に送った部分・401 の後の更新と呼び直し・Go から BFF への知らせ（逆向きの呼び出し）がどう見えるか | |
| Go のログに `trace_id` を出し、day25 ステップ6の問い合わせ番号（digest）からトレースにたどり着けるか | |
| `Authorization`・Cookie・トークンがスパンの属性に載らないか。サンプリングをどこで決めるか | |
