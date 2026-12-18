# Next.js の standalone の出力（next.config.ts の output: "standalone"）だけを、最後のイメージに入れる
FROM node:25-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
RUN npm run build

# 実行の段は distroless（day76 ステップ3）。シェル・npm・apk がなく、入口は node に決まっている。nonroot は uid 65532。
# 前は node:24-alpine で npm・yarn を rm していたが（day30）、下の層に約 24 MB（npm 18.8 MB・yarn 5.1 MB）が残っていた。
# 払うもの: docker exec で sh が使えない。Debian の直さない CVE が Trivy に残る（LOW・MEDIUM。CI は HIGH 以上の直せる物だけで止める）
FROM gcr.io/distroless/nodejs24-debian13:nonroot
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
# Service Worker・圏外の頁・アイコン（day87 ステップ1）。standalone には public/ が入らないので写す
COPY --from=build /app/public ./public
EXPOSE 3000
CMD ["server.js"]
