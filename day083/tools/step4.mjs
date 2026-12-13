// ステップ4: 1) 購入完了ページの再読み込みで成果が何件になるか  2) クッキースタッフィングで成果が誰に付くか
import { BROWSERS, launch } from './step1.mjs';
const ledger = async (path = '/ledger') => (await fetch(`http://127.0.0.1:8081${path}`)).json();
const browsers = BROWSERS.filter(([n]) => !n.includes('Playwright の既定'));

async function buy(page) {
  await Promise.all([page.waitForURL(/thanks/), page.click('#buy')]);
  await page.waitForLoadState('networkidle');
  return new URL(page.url()).searchParams.get('order');
}

await ledger('/reset');
const reload = [], stuffing = [];
for (const [name, type, prefs] of browsers) {
  const browser = await launch(type, prefs);
  // 1) 押して買い、購入完了を 1 回再読み込み
  let context = await browser.newContext({ ignoreHTTPSErrors: true });
  let page = await context.newPage();
  await page.goto('https://media.test/');
  await Promise.all([page.waitForURL(/shop\.test\/lp/), page.click('#ad')]);
  await page.waitForLoadState('networkidle');
  const order = await buy(page);
  await page.reload(); await page.waitForLoadState('networkidle');
  const conv = (await ledger()).conversions.filter((c) => c.order === order);
  const count = (m) => conv.filter((c) => c.method === m).length;
  reload.push({ browser: name, '(a)': count('a'), '(b)': count('b'), '(c)': count('c') });
  await context.close();

  // 2) M1 を押す → LP で離れる → media2.test（見えない画像）→ shop.test を直接開いて買う
  context = await browser.newContext({ ignoreHTTPSErrors: true });
  page = await context.newPage();
  await page.goto('https://media.test/');
  await Promise.all([page.waitForURL(/shop\.test\/lp/), page.click('#ad')]);
  await page.waitForLoadState('networkidle');
  await page.goto('https://media2.test/'); await page.waitForLoadState('networkidle');
  const m2clicks = Object.values((await ledger()).clicks).filter((c) => c.media === 'M2').length;
  await page.goto('https://shop.test/'); await page.waitForLoadState('networkidle');
  const order2 = await buy(page);
  const conv2 = (await ledger()).conversions.filter((c) => c.order === order2);
  const who = (m) => conv2.find((c) => c.method === m)?.media ?? 'なし';
  stuffing.push({ browser: name, '(a)': who('a'), '(b)': who('b'), '(c)': who('c'), 'M2 のクリックの台帳（累計）': m2clicks });
  await browser.close();
}
console.log('ASP が数えなかった /click:', JSON.stringify((await ledger()).rejected));
console.log('1) 購入完了を 1 回再読み込みした後の、同じ注文の成果の件数'); console.table(reload);
console.log('2) M1 を押した後に M2 の見えない画像を読み、直接買った時の成果の付き先'); console.table(stuffing);
