# ===== ステージ1: ビルド用（Node.jsでReactをHTML/JS/CSSに変換する） =====
FROM node:24-alpine AS build
WORKDIR /src

# 依存定義だけ先にコピーしてインストール（ソースだけの変更ならこのレイヤーはキャッシュが効く）
COPY package.json package-lock.json ./
RUN npm ci

COPY . .
# day12: SentryのDSN。Viteはビルド時に VITE_ で始まる環境変数をJSに埋め込む（compose.yaml の build.args から渡す）。
# 空ならSentryを初期化しない。ARGはこのステージの RUN の間だけ環境変数になり、実行用のイメージには残らない
ARG VITE_SENTRY_DSN=""
# day12: ソースマップのアップロード（vite.config.ts の sentryVitePlugin）に使う認証トークンは、ビルド用のシークレットで渡す。
# シークレットはこのRUNの間だけ /run/secrets/sentry_auth_token に見え、ARG・ENVと違ってイメージのレイヤーや履歴に残らない。
# （env=SENTRY_AUTH_TOKEN で直接環境変数にする書き方は、新しいDockerfileの構文（# syntax=...）が要るので使わない）
# シークレットがない時（CI）はファイルがなく、空になる → ソースマップを作らない
# day12: リリース名（コミットSHA）。vite.config.ts の sentryVitePlugin がSentryにリリースを作り、JSに埋め込む
ARG SENTRY_RELEASE=""
RUN --mount=type=secret,id=sentry_auth_token \
    SENTRY_AUTH_TOKEN="$(cat /run/secrets/sentry_auth_token 2>/dev/null)" npm run build

# ===== ステージ2: 実行用（nginxで静的ファイルを配信するだけ。Node.jsは入らない） =====
# -otel 付きの公式イメージには、OpenTelemetryのモジュール（ngx_otel_module）が入っている（無印には入っていない）。
# 入っているだけで読み込まれないので、load_module を nginx.conf の先頭（mainコンテキスト）に足す。
# conf.d/*.conf は http { } の中で読み込まれるので、load_module はそこには書けない。
# トレースするかどうかは otel-switch.conf で切り替える（既定は off。nginx.conf のコメント参照）
# ステージ名（runtime）は、CIでこのステージだけビルドキャッシュを使わない指定（no-cache-filters）に使う
FROM nginx:1.31-alpine-otel AS runtime
RUN sed -i '1i load_module modules/ngx_otel_module.so;' /etc/nginx/nginx.conf
# 公式イメージの作り直しを待たずに、Alpineで修正版が出ているOSパッケージを更新する
# （例: 2026-09-27時点でnginx:1.30-alpineのlibexpat 2.8.4にCVE-2026-93990、修正版2.8.5はAlpineに公開済み）
RUN apk upgrade --no-cache
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY otel-trace-off.conf /etc/nginx/conf.d/otel-switch.conf
COPY --from=build /src/dist /usr/share/nginx/html
