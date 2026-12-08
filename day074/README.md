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

## ステップ2: 一部の人だけに出す

flagd の `"targeting": {"fractional": [["on", 10], ["off", 90]]}` は、フラグの名前と targetingKey（利用者の ID）をハッシュ（murmur3）して割り振る。[step2.py](step2.py) で flags.json を段階ごとに書き換え、flagd に直接 1000人分の ID で判定させた（乱数は Python で同じ回数）。

| | 結果（1000人） |
|---|---|
| 10% で10回ずつ判定し、on と off を行き来した人 | **乱数 641人・ハッシュ 0人** |
| 10% の on の人数（2つのフラグ） | 110・110 |
| 別のフラグ2つを 10% にして両方 on | **10人**（名前を混ぜるので独立） |
| 10% → 50%（on を先に置く）で on のまま | 110人中 **110人**（50% は 487人） |
| 10% → 50%（on を後ろに置く）で on のまま | 103人中 **103人**。先に置いた時の10%とは **0人**が重なる |
| 変種3つ `a 10・b 10・off 80` → `a 30・b 10・off 60` で b のまま | 109人中 **0人**（a は 82人中 82人が残る） |

予想は「乱数約650人・ハッシュ0人」「100%」「約10人」（ユーザー、全部当たり）。Claude も同じで、②は「途中に別の変種を挟んだ時だけ崩れる」と予想し、当たった。

- **割り振りは「並べた順に区間を切る」**: 0〜99 の数を、並べた順に `[0,10)` が a、`[10,20)` が b… と切る。端の変種を広げても元の人は残るが、手前の変種を広げると後ろの区間がずれ、b の 109人は全員入れ替わった。A/B テストの途中で比率を変えると、b の人が全員別人になる。広げる変種は端に置くか、手前を動かさない
- **on を前に置くか後ろに置くかで、対象の人がまるごと変わる**（重なり 0人）。並べ替えは「割り振りのやり直し」と同じ
- **割合はぴったりではない**: 1000人で 10% の目標が 103〜110人、50% が 487〜513人。二項分布の揺れ（1000人で 10% なら ±9.5人が1標準偏差）

## ステップ3: カナリア

api2 だけ新しい版にし（`APP_VERSION`・`API2_VERSION` で応答に `X-Version`）、lb の振り分けを `LB_CONF` で選ぶ。[lb/canary-weight.conf](https://github.com/mtkhash/poc-sandbox/blob/day74/products/sns/lb/canary-weight.conf) は `weight=9`・`weight=1`、[lb/canary-split.conf](https://github.com/mtkhash/poc-sandbox/blob/day74/products/sns/lb/canary-split.conf) は `split_clients "$http_authorization" $go_pool { 10% canary; * stable; }`。[step3.py](step3.py) で 100人が lb 越しに20回ずつ叩いた（失敗0件。ログインの IP ごとの制限は `LOGIN_IP_BURST=10000`・`LOGIN_IP_EVERY=1ms` で緩めた）。

| 振り分け | 並べ方 | 両方の版を見た人 | canary の割合 |
|---|---|---|---|
| (a) 重み 9:1 | 1人ずつ20回 | **100人**（全員ちょうど2回） | 10% |
| (a) 重み 9:1 | 100人を1周ずつ | 0人（毎周同じ位置の10人が20回） | 10% |
| (a) 重み 9:1 | 97人を1周ずつ | 97人（全員2回） | 10% |
| (b) Authorization で固定 | どちらも | **0人** | 8% |

| (b) で全員のトークンを作り直す | 1回目 | 2回目 | 3回目 |
|---|---|---|---|
| 版が変わった人（stable→canary / canary→stable） | 21（15/6） | 27（11/16） | 17（7/10） |
| その後の canary の人 | 17 | 12 | 9 |

予想は「(a) 約90人・(b) 0人」「約18人」（ユーザー）、「(a) 100人・(b) 0人」「約18人」（Claude）。

- **nginx の重みはくじではなく、順に配る**（smooth weighted round-robin、`zone` で全ワーカーが共有）。10回に1回きっちり api2 へ行くので、20回叩けば全員が2回ずつ新しい版を見る。100人を1周ずつだと0人になったのは、100 が10で割り切れて毎周同じ人に当たっただけで、97人にすると全員2回
- **lb は利用者を知らない**: 固定に使えるのは Authorization の文字列だけで、トークンを作り直すたびに約2割（17〜27人）が引き直しになる。BFF は `ACCESS_TTL`（5分）ごとにトークンを作り直すので、同じ人が最短5分で版をまたぐ。Authorization のない要求（登録・ログイン）は空文字のハッシュで全部同じ側に行く
- **割合が粗い**: 100人で目標10人が 8〜17人。フラグ（ステップ2）は利用者の ID で決めるので、作り直しで変わらない
- compose の `<<: *api` は environment を丸ごと置き換えるので、environment に錨（`&api-env`）を付けて混ぜてから上書きした
