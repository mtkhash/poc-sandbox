# day79: マイクロサービスに分ける

EC の注文を、注文（order）・在庫（inventory）・決済（payment）の3サービスに分け、サービスごとに PostgreSQL を持たせる。同じ処理を1プロセス・1つの DB で書いたモノリス（mono）と比べる。day36 で SNS を「分けない」と決めた時に、分けると足りなくなると書いたもの（同期の呼び出し・取り残し・連鎖・結果整合・分散トレース・互換）を実測する。

## ステータス

進行中

## 進め方

1=速さ（mono と3サービス）、2=分散トレース、3=決済が落ちた時、4=決済が遅い時（タイムアウト・リトライ・ブレーカー）、5=補償と outbox、6=REST と gRPC、7=片方だけ先に出す時の互換、8=まとめ

## 構成

```
bench ─POST /orders─▶ order ──REST──▶ inventory（stock を減らし reservations に1行）
                        │ pg-order  ──REST──▶ payment（payments に1行。PAYMENT_DELAY・PAYMENT_FAIL で遅らせる・落とす）
                        ▼
                   orders を pending → confirmed
mono: 同じ5文を1つのトランザクション（COMMIT 1回）で
```

```sh
cd day079 && docker compose up -d --build
go run ./cmd/bench -url http://127.0.0.1:17900/orders   # mono（-n 1000 -warmup 100 が既定）
go run ./cmd/bench -url http://127.0.0.1:17901/orders   # 3サービス
```

ポート（127.0.0.1）: mono 17900・order 17901・inventory 17902・payment 17903。order は内訳を `Server-Timing` で返す。

## ステップ1: 注文1件の時間

1件ずつ順に 1,000 件（ウォームアップ 100 件は捨てる）、2回ずつ。単位は ms。

| 構成 | 回 | p50 | p95 | p99 | 平均 |
|---|---|---|---|---|---|
| mono | 1 | 1.019 | 1.917 | 3.087 | 1.156 |
| 3サービス | 1 | 1.655 | 2.417 | 6.538 | 1.861 |
| mono | 2 | 0.987 | 1.373 | 2.356 | 1.053 |
| 3サービス | 2 | 1.616 | 2.163 | 4.056 | 1.728 |

p50 で **1.6 倍**（+0.63ms）。予想（2〜3倍・Claude は約3倍）より小さい。

内訳（p50、2回目）: order の自分の DB 0.37（自動コミット2回）・在庫の呼び出し 0.47（中の処理 0.38）・決済の呼び出し 0.28（中 0.19）。mono の DB は 0.56。

- **1ホップの正味の手間は 0.09ms**（呼び出し − 相手の中の処理）。予想の 1ms の 1/10。同じ Docker の中の keep-alive の接続と小さな JSON では、ホップはほぼ只
- 差の大半は**ホップではなく DB**。3サービスの DB の合計（0.37+0.38+0.19=0.94）は mono の 0.56 より 0.38 長い。トランザクションが1回から4回に増え、BEGIN/COMMIT の往復が増えた分。Docker Desktop の VM の中ではコミットの待ちが短い（mono の全体で 0.56）ので、これでも小さく出ている
- どちらにも bench → サーバーの往復（約 0.45ms）が同じだけ乗るので、比が縮む
- 手元で 1.6 倍・+0.6ms なのは「同じ機械・TLS なし」の下限。別の機械・ゾーンをまたぐ（往復 0.5〜2ms）・mTLS を挟むと、ホップの手間がそのまま2倍・3倍と増える。**速さの代償は小さいが、つながりの長さに比例する**

## ステップ2: 分散トレース

受け口は `otelhttp.NewHandler`、order の送り口は `otelhttp.NewTransport`、DB は otelpgx（`OTEL_DB=1`）。全件を記録し（AlwaysSample）、溜めて送る（Batcher）先は `grafana/otel-lgtm` の Tempo（Grafana 17930・Tempo の API 17932）。`OTEL_EXPORTER_OTLP_ENDPOINT` が空なら計装なし（ステップ1と同じ）。

```sh
OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 [OTEL_DB=1] [ORDER_PLAIN_CLIENT=1] docker compose up -d --build
```

**切れ方**: order の送り口だけを計装なしにして（`ORDER_PLAIN_CLIENT=1`）3件流すと、**9本のトレース**ができ、どれもスパンは1つだった。traceparent が届かないので、在庫と決済は親のない新しいトレースを始める。order の側には呼び出しのスパンも出ない。全部を計装すると、1件が1本・16スパンの滝になる（3件目の例。ms）。

```
order POST /orders 4.31
├ INSERT 0.70
├ HTTP POST 1.33 ─ inventory POST /reservations 1.07（BEGIN 0.10・UPDATE 0.19・INSERT 0.40・COMMIT 0.25）
├ HTTP POST 1.47 ─ payment POST /authorizations 1.23（INSERT 0.95）
└ UPDATE 0.62
```

起動の直後の1件目は 74ms・21 スパン（新しい接続の最初の文に、準備のスパンがもう1段付く）。

**重さ**（p50 の2回の平均。ms）:

| 構成 | なし | HTTP | HTTP+DB | 1件のスパン（HTTP / +DB） |
|---|---|---|---|---|
| 3サービス | 1.638 | 1.785（+9.0%） | 1.949（+19.0%） | 5 / 16 |
| mono | 0.951 | 0.984（+3.4%） | 1.060（+11.5%） | 1 / 9 |

- 重さは**スパンの数にほぼ比例**する。HTTP のスパンは1つ約 30µs（mono +0.033ms/1、3サービス +0.147ms/5）、DB のスパンは1つ 10〜15µs
- 1ホップの正味は 0.10 → 0.14ms（送り口のスパンとヘッダーの書き込み、受け口の読み取り）
- 分けると1件のスパンが増える（HTTP で 1 → 5）ので、**同じ計装でも分けた側が重い**。ただし +0.15ms は、1件が数十 ms の実際のサービスでは誤差になる。今日は1件が 1.6ms と短いので割合が大きく見えている
- 届いたスパンは、終わった数と Tempo の受けた数が HTTP で 13,200・HTTP+DB で 55,010 とどちらも一致した（溢れ・断りは 0）。1件ずつ順に流す速さでは、溜めて送るキュー（2,048）は溢れない
