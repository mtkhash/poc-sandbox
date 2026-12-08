# day73: エッジ（Cloudflare Workers ＋ D1/KV と Cloud Run）

## ステータス

進行中

同じ小さな API を、Cloudflare Workers（TS・V8 isolate・全拠点）と Cloud Run（Go・コンテナ・asia-northeast1）に置いて比べる。Workers はコンテナを起こさず利用者の近くで動く代わりに、JS/WASM だけ・CPU 時間とメモリの上限があり、データ（D1・KV）は1か所か結果整合になる。

1=準備とデプロイ、2=冷えた起動、3=置き場所、4=データ（D1・KV）、5=制限、6=まとめ。

```sh
cd day073/worker && npm ci && npx wrangler login   # wrangler 4.171.1
npx wrangler deploy --var VERSION:v1               # URL を ../logs/workers-url に
# Cloud Run は Artifact Registry の day73 にイメージを置き、サービス day73-edge（max-instances 1）。URL を logs/cloudrun-url に
cd .. && ./step1.sh workers v2 && ./step1.sh cloudrun v2   # ステップ1
```

## ステップ1: デプロイの時間

[step1.sh](step1.sh) で「コマンドを打ってから、新しい版が返るまで」を測った。Worker は [worker/src/index.ts](worker/src/index.ts)、Cloud Run は [run/main.go](run/main.go)（版はビルドの時にバイナリに焼き込み、毎回ビルドし直す）。

| | ビルドと push（Workers は `wrangler deploy` 全体） | `gcloud run deploy` | 新しい版が返るまで | 合計 |
|---|---|---|---|---|
| Workers（3回） | 4.5〜5.5s | — | 0.1〜2.7s | **4.6〜7.4s** |
| Cloud Run・QEMU でビルド（3回） | 32.5〜33.7s | 8.3〜9.8s | 0.1s | **42.1〜42.7s** |
| Cloud Run・クロスコンパイル（2回） | 10.3〜11.3s | 9.5s | 0.2s | **20.0〜21.0s** |

予想は「Workers が10倍以上速い」（ユーザー）・「10倍前後」（Claude）。実際は約7倍、ビルドを直して約4倍。

- **Workers で上げて配るのは約1.8秒**（上げる 1.11秒・切り替え 0.65秒）。残りは npx と wrangler の起動（1.6秒）とまとめる時間。上げる JS は 0.60KiB（gzip 0.36KiB）、イメージは 7.87MB。全拠点への反映は、1回目だけ 2.7秒、あとは wrangler が終わった時には済んでいた
- **Cloud Run の遅さの半分は手元のビルド**: arm64 の Mac で amd64 のイメージを作ると、Go のビルドが QEMU の上で 34秒。ビルドを手元の CPU で行い Go のクロスコンパイルにする（[run/Dockerfile](run/Dockerfile) の `FROM --platform=$BUILDPLATFORM`・`GOARCH`）と、ビルドと push は約10秒
- **Cloud Run は基盤側で 9.5秒**: リビジョンを作り、コンテナを1台起こして準備を確かめてから通信を切り替える。Workers にはこの段階がない
- workers.dev を初めて使う時は、サブドメインができるまで 16秒ほど `error code: 1042` を返した

## ステップ2: 冷えた起動

両方に `?hold=ms`（待ってから返す）を足し、[step2.py](step2.py) で TTFB（hold の 500ms を引いた値）を測った。Cloud Run は concurrency 1・最大5台で、リビジョンを作り直してから5本を同時に送り、新しく起きた台に受けさせた（3回）。Workers はデプロイ直後に新しい接続で10本（3回）。冷えた台は応答の `hits: 1` で見分けた。

| | 冷えた1回目 | 温まった時 | 差 |
|---|---|---|---|
| Cloud Run（新しく起きた台 8回） | **264〜447ms** | 50〜55ms（時々 88〜138ms） | **+210〜400ms** |
| Workers（新しい isolate 19回） | 51〜176ms | 同じ isolate の2回目以降 11回: 60〜238ms | **見えない** |
| 待たせず20本（温まった時の中央値） | | Cloud Run 49ms・Workers 64ms | |

予想は Cloud Run「100〜500ms」・Workers「差が見えない」（ユーザー、どちらも当たり）、「0.5〜2秒」「10〜50ms」（Claude）。

- **Cloud Run の冷えた分は基盤側**: 冷えた台の `uptimeMs` は応答の時点で 545〜590ms（hold 500ms 込み）で、Go のプロセスは起きて 45〜90ms で受けた。残りの約250ms はマシンの割り当てとコンテナの起動。依存の多い Java や Node だと、この中の起動が伸びる
- **Workers は冷えた起動がしょっちゅう起きて、見えない**: 10本で 6〜8 個の別の isolate が受けた（成田の中の別々のマシン）
- **デプロイ直後は古い版も返る**: 2回目のデプロイ直後の10本のうち2本は1つ前の版
- 東京から温まった時は、どちらも 50〜65ms で差がない

## ステップ3: 置き場所

米国東部（us-east4）に「測る係」（[prober/main.go](prober/main.go)。URL を渡すと叩く口なので `--no-allow-unauthenticated`）を置き、[step3.sh](step3.sh) で毎回新しい接続で10回ずつ叩いた（2回）。`/origin?n=3` は、Worker が東京の Cloud Run を3回続けて呼ぶ（東京の DB の代わり）。②は [worker/wrangler.jsonc](worker/wrangler.jsonc) の `env.tokyo` で `placement: { mode: "targeted", region: "gcp:asia-northeast1" }` にした別の Worker。Worker が実際に動いた拠点は、中から `cdn-cgi/trace` を呼んで出口の `colo` で見た。

| | TTFB 中央値（2回） | 中身 |
|---|---|---|
| (a) Workers `/` | **38・47ms** | IAD で動いて返す |
| (a) Cloud Run（東京）`/` | **182・186ms** | TLS 4ms（入口は米国）＋東京まで1往復 |
| (b) ① 何もしない `/origin?n=3` | **604・622ms** | IAD で動き、東京へ 173〜225ms × 3 |
| (b) ② 東京に置く `/origin?n=3` | **300・312ms** | 入口 IAD・動いたのは NRT（`cf-placement: remote-NRT`）。東京へ 13〜64ms × 3 |

予想は (a)「Workers が 100〜300ms 速い」・(b)「② が少し速い（200ms 未満）」（ユーザー）、(a) 同じ・(b)「② が 200ms 以上速い」（Claude）。

- **差は遠い往復の回数そのまま**: ① は東京へ約190ms を3回、② は入口から東京の Worker まで約200ms を1回。600 − 300ms ≒ 遠い往復2回ぶん
- **① は東京の Cloud Run を直接叩くより3倍遅い**（約610ms 対 約185ms）。エッジで速いのはデータを使わない処理（リダイレクト・認証の確認・振り分け）だけで、1か所のデータを何回も読むなら DB の近くに置く（`targeted`・`smart`）= リージョンのサーバーと同じ形になる
- (a) の差の約140ms は東京への1往復。Cloud Run も入口（GFE）は利用者の近くで、TLS はそこで済む

## ステップ4: データ（D1 と KV）

`wrangler d1 create day73 --location apac`（本体は**香港 HKG** に置かれた）と KV を Worker に binding でつなぎ、`/d1`・`/kv`（読む）と `/kv/put`（`x-lab-token` が合う時だけ書く）を足した。[step4.py](step4.py) の `speed` は米国東部の測る係と手元（東京）から10回ずつ、`stale` は米国に古い値の写しを作らせてから東京で書き、米国から1秒おきに読んだ（3回）。

| 1回読む | TTFB 中央値（米国 / 東京） | Worker の中の読み（米国 / 東京） |
|---|---|---|
| D1 | **272ms** / 130ms | 229ms / 60ms |
| KV（写しあり） | **47ms** / 79ms | 2ms / 2ms |

| 回 | 書く前に米国で | 書いた直後の東京 | 米国で新しい値が見えるまで |
|---|---|---|---|
| 1〜3 | old | new | **49.8・50.1・49.4秒** |

予想は「KV が 50〜150ms 速い」「数秒〜20秒」（ユーザー）、「KV が 150ms 以上速い」「30〜60秒」（Claude）。

- **D1 は本体までの往復がそのまま乗る**（IAD〜HKG で 229ms）。場所は地域でしか選べず、`apac` で東京でなく香港になり、東京からも 60ms
- **KV は書いても他の拠点の写しを消さない**: 写しは読まれてから既定60秒使われる。書く約10秒前に米国で読ませたので残り約50秒が古いまま（3回とも同じ = 期限切れを待つ仕組み。最悪は約60秒）。設定・フラグ・作り置き向きで、在庫・残高・ログインの状態には向かない
- 書いた東京ではすぐ新しい値が見えた（東京はこの鍵の写しを持っていなかった）

## ステップ5: CPU 時間の上限

両方に同じ計算の口 `/cpu?n=` を足し（`spin`）、[step5-calibrate.mjs](step5-calibrate.mjs) で手元の Node（V8）の CPU 時間から n を決め（1億回 = 126ms）、[step5.sh](step5.sh) で東京から5回ずつ送った。Cloudflare が数えた CPU 時間は `wrangler tail --format json` の `cpuTime`。

| 手元の CPU | Workers 成功/5 | `cpuTime` | Cloud Run 成功/5（中の時間） |
|---|---|---|---|
| 5ms | 5 | 8〜126ms | 5（5ms） |
| 10ms（無料の上限） | 5 | 12〜175ms | 5（10ms） |
| 20ms | 5 | 37〜272ms | 5（20〜21ms） |
| 50ms | 5 | 62〜988ms | 5（52〜54ms） |
| 100ms | 5 | 92〜1,013ms | 5（112〜143ms） |
| 300ms | **3**（503 `error code: 1102` が2） | 通った 275〜1,115 / 止まった 924・2,020ms | 5（380〜415ms） |
| 1秒 | **2**（1102 が3） | 通った 912・1,411 / 止まった 20・2,020・2,020ms | 5（1,378〜1,488ms） |

予想は「50〜100ms で失敗」（ユーザー）・「300ms〜1秒で失敗」（Claude）。

- **10ms は1回ごとの線ではない**: `cpuTime` 1,411ms でも通り、止まったのは 2,020ms で打ち切られた3回と 924・20ms の2回。同じリクエストでも通るかは毎回変わり、10ms を超える処理は当てにできない。止まると 503 で、アプリ側では扱えない
- **数えられる CPU 時間が大きくばらつく**: 手元で 10ms の計算が 12〜175ms。1本の接続で12回送り同じ isolate が7回受けても 35〜210ms で、2回目以降が速くなる形ではなかった（新しい isolate の最適化前の遅さでは説明できない）。上限と有料プランの課金はこの値で決まる
- Cloud Run は1秒の計算も全部通り、ぶれも小さい（手元の約1.4倍）
