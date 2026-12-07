// ステップ1: Checkout を 4242 で N 回払い、ブラウザ側の時刻を出す（サーバー側の時刻は arrivals）
// node step1.mjs [回数]
import { chromium } from 'playwright';

const n = Number(process.argv[2] ?? 5);
const browser = await chromium.launch();
const rows = [];
for (let i = 0; i < n; i++) {
  const page = await browser.newPage({ locale: 'ja-JP', viewport: { width: 1400, height: 1000 } });
  await page.goto('http://localhost:8072/');
  await page.click('#buy');
  await page.waitForURL(/checkout\.stripe\.com/);
  // 新しい Checkout は入力欄を Elements の iframe の中に置く
  const f = page.frameLocator('iframe[src*="elements-inner-habanero"]');
  await f.locator('#linkAuthentication-emailInput').fill(`buyer${i}@example.com`);
  await f.locator('#payment-numberInput').fill('4242424242424242');
  await f.locator('#payment-expiryInput').fill('1234');
  await f.locator('#payment-cvcInput').fill('123');
  await f.locator('#payment-nameInput').fill('Test Buyer');
  const optIn = f.locator('#payment-linkOptInInput');
  if (await optIn.isChecked().catch(() => false)) await optIn.uncheck({ force: true });
  const clicked = Date.now();
  await f.getByRole('button', { name: '支払う', exact: true }).click();
  await page.waitForURL(/localhost:8072\/success/, { timeout: 60000 });
  const back = Date.now();
  const status = await page.textContent('#status');
  const sid = new URL(page.url()).searchParams.get('session_id');
  rows.push({ i, sid, clicked: new Date(clicked).toISOString(), click_to_success_ms: back - clicked, status_on_page: status });
  await page.close();
}
console.table(rows);
await browser.close();
