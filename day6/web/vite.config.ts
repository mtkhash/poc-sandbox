import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// 開発中のAPIの転送先（docker composeのapiは127.0.0.1:8081に公開している。go run . なら API_TARGET=http://localhost:8080）
const apiTarget = process.env.API_TARGET ?? 'http://localhost:8081'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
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
