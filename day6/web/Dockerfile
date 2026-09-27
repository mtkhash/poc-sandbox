# ===== ステージ1: ビルド用（Node.jsでReactをHTML/JS/CSSに変換する） =====
FROM node:24-alpine AS build
WORKDIR /src

# 依存定義だけ先にコピーしてインストール（ソースだけの変更ならこのレイヤーはキャッシュが効く）
COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npm run build

# ===== ステージ2: 実行用（nginxで静的ファイルを配信するだけ。Node.jsは入らない） =====
FROM nginx:1.30-alpine
# 公式イメージの作り直しを待たずに、Alpineで修正版が出ているOSパッケージを更新する
# （例: 2026-09-27時点でnginx:1.30-alpineのlibexpat 2.8.4にCVE-2026-93990、修正版2.8.5はAlpineに公開済み）
RUN apk upgrade --no-cache
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
