import { defineConfig } from 'astro/config';
import react from '@astrojs/react';

// output: 'static'（既定）。ビルドの時に全ページの HTML を作り、書き出す。配るのは nginx（後で CDN）
export default defineConfig({
  // .jsx の部品を使えるようにする。client:* を付けた部品だけが、ブラウザで動く島になる（付けなければビルドの時に HTML にして終わり）
  integrations: [react()],
  // build.sh が releases/<時刻>/ を渡す。成功してから current を付け替える
  outDir: process.env.OUT_DIR ?? './dist',
  // ページは /2/index.html の形で書き出す。既定ではリンクが /2 になり、nginx が /2/ へ 301 を返すので、1往復むだになった
  trailingSlash: 'always',
});
