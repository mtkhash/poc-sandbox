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
