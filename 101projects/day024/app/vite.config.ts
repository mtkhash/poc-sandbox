import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // 開発サーバーは、知らない Host ヘッダーのリクエストを 403 で断る（DNS リバインディング対策）。
    // Playwright のコンテナから host.docker.internal で開くので、その名前だけを許す
    allowedHosts: ['host.docker.internal'],
  },
})
