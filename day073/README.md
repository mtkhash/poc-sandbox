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
