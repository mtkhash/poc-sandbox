import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// 開発中のAPIの転送先（docker composeのapiは127.0.0.1:8081に公開している。go run . なら API_TARGET=http://localhost:8080）
const apiTarget = process.env.API_TARGET ?? 'http://localhost:8081'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  // day12: .env は day006/ に1つだけ置き、Composeと共有する（VITE_SENTRY_DSN）。Viteは VITE_ で始まる変数だけをブラウザ側に渡す。
  // Dockerのビルド（コンテキストは web/）には .env が入らないので、ビルド引数の VITE_SENTRY_DSN（環境変数）が使われる
  envDir: '..',
  server: {
    // ブラウザからは同じオリジン（localhost:5173）へのリクエストに見えるので、CORSの設定が要らない
    proxy: {
      '/api': apiTarget,
      // 短縮URL（/ + 英数字6文字）もAPIに転送してリダイレクトさせる。
      // ^ で始まるキーは正規表現として扱われる。/src/... などViteのファイルとは形が違うので衝突しない
      '^/[0-9A-Za-z]{6}$': apiTarget,
    },
  },
})
