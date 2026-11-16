# Next.js の standalone の出力（next.config.ts の output: "standalone"）だけを、最後のイメージに入れる
FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
# 実験用（day59 ステップ6）。Server Action の本文の上限（next.config.ts）
ARG LAB_ACTION_BODY_LIMIT=
RUN LAB_ACTION_BODY_LIMIT=$LAB_ACTION_BODY_LIMIT npm run build

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
# 実行には node だけを使う。ベースイメージの npm・yarn・corepack（SBOM の npm の 234 件中 145 件、Trivy の HIGH 4 件の全部）を消す（day30 ステップ5）。
# 下の層には残る（イメージは小さくならない）が、コンテナの中からは見えず、Trivy も SBOM も数えない
RUN rm -rf /usr/local/lib/node_modules /opt/yarn-* /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /usr/local/bin/yarn /usr/local/bin/yarnpkg
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
USER node
EXPOSE 3000
CMD ["node", "server.js"]
