# day74: フィーチャーフラグとカナリア

## ステータス

進行中

SNS（`products/sns/`）に、機能の単位で切り替えるフィーチャーフラグ（OpenFeature＋flagd）と、台の単位で新しい版を少しだけ出すカナリア（lb の nginx）を足して比べる。フラグは「デプロイ」と「公開」を分け、再デプロイなしで戻せる代わりに、新旧2つの道をコードに持ち、片付けないと溜まる。

1=フラグの置き場所と効くまでの時間、2=一部の人だけに出す、3=カナリア、4=壊れた新機能を見つけて戻す、5=フラグの片付け、6=まとめ。

```sh
cd products/sns
FLAGD_HOST=flagd docker compose --profile lb --profile flags up -d --build   # flagd（:8013）と api・api2・lb（:8103）
cd ../../day074 && python3 step1.py B 1 && python3 step1.py A 1
```

## ステップ1: フラグの置き場所と、効くまでの時間

`api/flags.go` で、`FLAGD_HOST` があれば OpenFeature（go-sdk v1.20.1）＋flagd の provider（RPC、v0.8.1）に、利用者の ID を targetingKey にして聞く。なければ環境変数 `TIMELINE_V2=1` で全員 on。flagd（v0.19.0）は `flags/flags.json` の `timeline_v2` を読む。`GET /timeline` は通った道を `X-Timeline-Variant: v1|v2`、答えた台を `X-Instance` で返す。[step1.py](step1.py) で lb 越しに 20ms おきに叩き、A（環境変数を付けて `docker compose up -d api api2` で作り直す）と B（flags.json の defaultVariant を off→on）を比べた。

| | 全部 v2 になるまで | 失敗（20ms おき） |
|---|---|---|
| A 環境変数で作り直す（3回） | **10.8〜11.2s** | **427〜460件**（全部 502） |
| B flagd のファイルを書き換える（5回） | **0.19〜1.41s** | **0件** |

予想は「B が10倍以上速い」「A だけ数件〜数十件」（ユーザー）、「B が10倍以上速い」「A だけ数十〜100件」（Claude）。速さは当たり、A の失敗は2人とも大きく外れた。

- **A の 11秒はプロセスが止まっていた時間ではない**: 止まっていたのは約1秒（kill→die 0.1〜0.2s、die→start 0.75〜0.86s）。compose は2台を同時に作り直し（kill の差 3ms 以内）、lb が両方の台で1回ずつ `Connection refused` を受けた。nginx の既定（`max_fails=1`・`fail_timeout=10s`）で両方を10秒外し、その間は `no live upstreams` の 502 を待たずに返し続けた。day59 の graceful shutdown は、1台ずつ入れ替えないと効かない
- **B の 0.2〜1.4秒は flagd の見張りの周期**: Kubernetes の外では fsnotify ではなく1秒ごとの stat（起動のログに `"sync": "fileinfo"`）。変わると api にストリームで知らせ、api は覚えた判定を捨てる。2台の切り替わりの差は約20ms
- **判定の手間**: provider が判定を覚える（LRU）と p50 2µs・p99 8µs。覚えない（`FLAGD_CACHE=disabled`、毎回 RPC）と p50 290µs・p99 531µs。起動直後の1回目は 1.3〜1.7ms。`/timeline` 全体（p50 約1.2ms）に比べ、覚えれば無視できる
