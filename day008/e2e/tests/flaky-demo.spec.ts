import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'

// ステップ3の実験用。わざと不安定なテストを含むので、FLAKY_DEMO=1 の時だけ動かす
// 例: FLAKY_DEMO=1 npx playwright test flaky-demo --repeat-each=20
test.skip(!process.env.FLAKY_DEMO, 'FLAKY_DEMO=1 の時だけ実行する実験用のテスト')

// 作成API（POST /api/links）の応答を0〜maxMsのランダムな時間だけ遅らせる。
// 本番のネットワークやCIのランナーの混み具合で、応答時間がばらつく状況の再現
async function delayCreate(page: Page, maxMs: number) {
  await page.route('**/api/links', async (route) => {
    if (route.request().method() === 'POST') {
      await new Promise((r) => setTimeout(r, Math.random() * maxMs))
    }
    await route.continue()
  })
}

async function submit(page: Page) {
  const url = `https://example.com/?e2e=${randomUUID()}`
  await page.goto('/')
  await page.getByRole('textbox', { name: '短縮するURL' }).fill(url)
  await page.getByRole('button', { name: '短縮する' }).click()
  return page.getByRole('listitem').filter({ hasText: url })
}

test('NG: 固定時間待ってから、その瞬間の状態を確かめる', async ({ page }) => {
  await delayCreate(page, 1000)
  const row = await submit(page)
  // 「たぶん0.5秒あれば終わる」という推測で待つ。遅い時は間に合わず、速い時は無駄に待つ
  await page.waitForTimeout(500)
  // isVisible() は待たずにその瞬間の状態を返す
  expect(await row.isVisible()).toBe(true)
})

test('OK: 条件を満たすまで自動で再試行するアサーション', async ({ page }) => {
  await delayCreate(page, 1000)
  const row = await submit(page)
  // 見えた瞬間に次へ進む（最大5秒まで再試行）。速い時は速く、遅い時は待つ
  await expect(row).toBeVisible()
})

test('OK でも限度はある: 期限（既定5秒）を超える遅さ', async ({ page }) => {
  await delayCreate(page, 8000)
  const row = await submit(page)
  await expect(row).toBeVisible()
})
