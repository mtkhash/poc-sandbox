// ステップ3: 広告ブロッカーを真似て、asp.test への部品の取得（JS・画像）だけを止める。上の画面の移動（/click の 302）は通す
import { BROWSERS, clickAndBuy, launch } from './step1.mjs';
const ledger = async (path = '/ledger') => (await fetch(`http://127.0.0.1:8081${path}`)).json();
await ledger('/reset');
const rows = [];
for (const [name, type, prefs] of BROWSERS.filter(([n]) => !n.includes('Playwright の既定'))) {
  const browser = await launch(type, prefs);
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  const blocked = [];
  await context.route('https://asp.test/**', (route) => {
    const r = route.request();
    if (r.isNavigationRequest()) return route.continue();
    blocked.push(new URL(r.url()).pathname);
    return route.abort('blockedbyclient');
  });
  const order = await clickAndBuy(context);
  const conv = (await ledger()).conversions.filter((c) => c.order === order);
  const mark = (m) => (conv.find((c) => c.method === m)?.media ? '付いた' : 'なし');
  rows.push({ browser: name, '(a)': mark('a'), '(b)': mark('b'), '(c)': mark('c'), '止めた取得': [...new Set(blocked)].join(' ') });
  await browser.close();
}
console.table(rows);

// 強い設定: 上の画面の移動（/click）も止める（Chromium だけ）
{
  const [, type] = BROWSERS[0];
  const browser = await launch(type);
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  await context.route('https://asp.test/**', (route) => route.abort('blockedbyclient'));
  const page = await context.newPage();
  const n0 = Object.keys((await ledger()).clicks).length;
  await page.goto('https://media.test/');
  await page.click('#ad').catch(() => {});
  await page.waitForTimeout(1000);
  const n1 = Object.keys((await ledger()).clicks).length;
  console.log('/click も止めた時: 画面', page.url(), '／ ASP のクリックの台帳に増えた数', n1 - n0, '件');
  await browser.close();
}
