import { defineConfig } from 'cypress'

// テスト対象はPlaywrightと同じく、Composeで起動したday6（nginx経由の本番相当の構成）
export default defineConfig({
  e2e: {
    baseUrl: process.env.BASE_URL ?? 'http://localhost:8080',
    // 各テストの後に一覧のサポートファイル（cypress/support/e2e.ts）を読まない
    supportFile: false,
    // 失敗時のスクリーンショットは既定で保存される。動画は既定でオフ
    video: false,
  },
})
