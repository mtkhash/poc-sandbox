import type { NextConfig } from "next";

const config: NextConfig = {
  // Docker のイメージを小さくするため、動かすのに要るファイルだけを .next/standalone に集める
  output: "standalone",
  // next dev が web/AGENTS.md（AI 向けの注意書き）を作らないようにする
  agentRules: false,
};

export default config;
