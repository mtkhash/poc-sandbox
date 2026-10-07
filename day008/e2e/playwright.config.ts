import { defineConfig, devices } from '@playwright/test'

// テスト対象はComposeで起動したday6（nginx経由の本番相当の構成）。
// 起動は外で行う: cd day006 && docker compose up --build --wait
export default defineConfig({
  testDir: './tests',
  // 同じファイル内のテストも別々のワーカーで並列に動かす。各テストは一意なデータだけを触るので干渉しない
  fullyParallel: true,
  // CIで test.only を消し忘れたら失敗させる（1本だけ走って「通った」ことにならないように）
  forbidOnly: !!process.env.CI,
  // CIでは失敗をPRの該当行に注釈として出す（github）。HTMLレポートは失敗時にartifactとして保存する
  reporter: process.env.CI
    ? [['github'], ['list'], ['html', { open: 'never' }]]
    : [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: process.env.BASE_URL ?? 'http://localhost:8080',
    // 失敗した時の証拠。記録は全テストで行い、成功したテストの分は捨てる
    // トレース: 操作ごとのDOMのスナップショット・ネットワーク・コンソール。npx playwright show-trace で見る
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
