# SNS（主軸の構成のアプリ）

ルートの README の「主軸の構成」で組むアプリ。フォロー・鍵アカウント・いいね・タイムラインのある SNS。day25 で作り、以後の day はこのコードを直接育てる（day ごとに複製しない）。

```
ブラウザ ──Cookie（sid）──▶ Next.js の BFF（web）──Bearer JWT──▶ Go の API（api）──▶ PostgreSQL（db）
```

## 動かす

```sh
docker compose --profile web up -d --build   # db・api・web
# トレースも見る時（lgtm 約 714 MiB）
OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 docker compose --profile web --profile trace up -d --build
products/sns/check-generated.sh              # 仕様から Go と TS を生成し直し、差がないか
```

- ポート（どれも `127.0.0.1`）: Next.js 8100・Go 8101・PostgreSQL 5436・Grafana 3000・OTLP 4318・Tempo 3200
- Next.js を開発サーバーで動かす時は `cd web && npm run dev`（同じ 8100）
- 実験用の口（`LAB_*`・`/lab/timeline`）は環境変数を付けた時だけ開く。値は [compose.yaml](compose.yaml) のコメント
- [tools/trace.mjs](tools/trace.mjs): Tempo のトレースを木の形で出す（`node tools/trace.mjs '{name="GET /timeline"}'`）

## 中身

| 場所 | 中身 |
|---|---|
| [openapi.yaml](openapi.yaml) | 約束。Go（[api/oapi/](api/oapi/)）と TS（[web/src/lib/api/schema.d.ts](web/src/lib/api/schema.d.ts)）をここから生成する |
| [api/](api/) | Go の API。見える範囲の決まり（`canSeeSQL`）・認証・Problem Details・計装 |
| [web/](web/) | Next.js の BFF。画面・ログインの状態（BFF の表）・作り置き・エラーの言葉 |
| [db/migrations/](db/migrations/) | 表。初回の起動で番号順に流れる（作り直す時は `down -v`） |

## day ごとの変更

各 day の終わりの状態に、タグ `dayNN` を付けている。その day に足したものは `git diff <前のタグ>..<タグ> -- products/sns/` で見られる。コードのコメントの「ステップN」は、day の名前がなければ day25 のステップ。

| day | 足したもの | タグ |
|---|---|---|
| [day25](../../day025/README.md) | 仕様と Go の API、Next.js の BFF、2段の認証、集約、作り置き、エラーの伝え方 | `day25` |
| [day26](../../day026/README.md) | OpenTelemetry（Go・Next.js・pg）、ログとトレースをつなぐ、サンプリング | `day26` |

day25・day26 の時は `day025/`・`day026/` に置いていた（タグの時点ではそこにある）。
