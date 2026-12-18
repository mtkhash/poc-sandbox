import { defineConfig } from 'astro/config';

// B: 全ページをビルドの時に作り、nginx が配る（day20 と同じ）。build.sh が releases/<時刻>/ を渡す
export default defineConfig({
  outDir: process.env.OUT_DIR ?? './dist',
  trailingSlash: 'always',
});
