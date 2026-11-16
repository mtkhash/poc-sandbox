import path from "node:path";
import type { NextConfig } from "next";

const config: NextConfig = {
  // Docker のイメージを小さくするため、動かすのに要るファイルだけを .next/standalone に集める
  output: "standalone",
  // X-Powered-By: Next.js を付けない（day59 ステップ6）。使っている物と版の手がかりを外に出さない
  poweredByHeader: false,
  // next dev が web/AGENTS.md（AI 向けの注意書き）を作らないようにする
  agentRules: false,
  // 'use cache' で作り置きする（ステップ5）。Cookie などを読む部分は <Suspense> の中に置く決まりになる
  cacheComponents: true,
  partialPrefetching: true,
  // 'use cache' の置き場所（day56 ステップ5）。CACHE_REDIS_URL があれば Redis、なければ既定のメモリ（cache-handler.cjs が起動の時に選ぶ）
  cacheHandlers: { default: path.join(process.cwd(), "cache-handler.cjs") },
  // 実験用（day59 ステップ6）。Server Action の本文の上限（既定 1mb）。standalone はビルドの時の設定を焼き込むので、ビルドの引数で渡す
  ...(process.env.LAB_ACTION_BODY_LIMIT
    ? { experimental: { serverActions: { bodySizeLimit: process.env.LAB_ACTION_BODY_LIMIT as `${number}kb` } } }
    : {}),
};

export default config;
