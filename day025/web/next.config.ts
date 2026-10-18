import type { NextConfig } from "next";

const config: NextConfig = {
  // Docker のイメージを小さくするため、動かすのに要るファイルだけを .next/standalone に集める
  output: "standalone",
  // next dev が web/AGENTS.md（AI 向けの注意書き）を作らないようにする
  agentRules: false,
  // 'use cache' で作り置きする（ステップ5）。Cookie などを読む部分は <Suspense> の中に置く決まりになる
  cacheComponents: true,
  partialPrefetching: true,
};

export default config;
