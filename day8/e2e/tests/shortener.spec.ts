import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'

// DBは全テスト（全ワーカー）で共有している。「先頭の行 = 自分が作った行」とは限らないので、
// テストごとに一意なURLを作り、そのURLを含む行を探す（並列に実行しても他のテストの行を触らない）
function uniqueUrl(base = 'https://example.com/') {
  return `${base}?e2e=${randomUUID()}`
}

async function shorten(page: Page, url: string) {
  await page.getByRole('textbox', { name: '短縮するURL' }).fill(url)
  await page.getByRole('button', { name: '短縮する' }).click()
  // 行が見つかるまで待ってから返す（expectは条件を満たすまで自動で再試行する）
  const row = page.getByRole('listitem').filter({ hasText: url })
  await expect(row).toBeVisible()
  return row
}

// 要素は役割（role）と見た目の文言で探す。CSSクラスはデザイン変更で変わりやすいので使わない
test('URLを短縮すると一覧に出る', async ({ page }) => {
  const url = uniqueUrl()
  await page.goto('/')
  const row = await shorten(page, url)

  await expect(row).toContainText('99 クリック')
  // 入力欄は作成後に空に戻る
  await expect(page.getByRole('textbox', { name: '短縮するURL' })).toHaveValue('')
})

test('http/https以外のURLはAPIのエラーメッセージが出る', async ({ page }) => {
  await page.goto('/')
  // type="url" の入力欄はブラウザの検証があるので、ftp:// のような「URLとしては正しい」値でAPI側の検証を通す
  await page.getByRole('textbox', { name: '短縮するURL' }).fill('ftp://example.com/file')
  await page.getByRole('button', { name: '短縮する' }).click()

  await expect(page.getByRole('alert')).toHaveText(
    'http:// または https:// で始まるURLを指定してください',
  )
})

test('短縮URLを開くとリダイレクトされ、クリック数が増える', async ({ page, baseURL }) => {
  // リダイレクト先を外部サイトにするとネットワークに依存するので、アプリ自身のURLにする
  const target = uniqueUrl(`${baseURL}/`)
  await page.goto('/')
  const row = await shorten(page, target)

  // target="_blank" なので新しいタブ（popup）で開く
  const popupPromise = page.waitForEvent('popup')
  await row.getByRole('link').click()
  const popup = await popupPromise
  await expect(popup).toHaveURL(target)
  await popup.close()

  await page.getByRole('button', { name: '更新' }).click()
  await expect(row).toContainText('1 クリック')
})

test('コピーボタンで短縮URLがクリップボードに入る', async ({ page, context }) => {
  // クリップボードの読み書きはブラウザの権限が必要（実際のブラウザではユーザーに許可を求める）
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto('/')
  // shorten() が行の出現を待つ。textContent() は待たずにその瞬間の値を返すので、待たずに先頭の行を読むと
  // APIの応答前に前のテストで作った行のコピーボタンを押してしまう（初回の実行で実際に失敗した）
  const row = await shorten(page, uniqueUrl())
  const short = await row.getByRole('link').textContent()
  await row.getByRole('button', { name: 'コピー' }).click()

  await expect(row.getByRole('button', { name: 'コピーしました' })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(short)
})

test('削除は確認ダイアログでOKした時だけ消える', async ({ page }) => {
  await page.goto('/')
  const row = await shorten(page, uniqueUrl())
  const short = (await row.getByRole('link').textContent())!

  // window.confirm はPlaywrightでは既定で「キャンセル」される。1回目はキャンセルして残ることを確認する
  page.once('dialog', (dialog) => dialog.dismiss())
  await row.getByRole('button', { name: '削除' }).click()
  await expect(row).toBeVisible()

  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toBe(`${short} を削除しますか？`)
    await dialog.accept()
  })
  await row.getByRole('button', { name: '削除' }).click()
  await expect(row).toHaveCount(0)
})
