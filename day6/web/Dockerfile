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
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
