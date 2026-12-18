// ステップ5: 広告のリンクの rel を変えた 3 つの版で押し、ASP の /click に届いた Referer を見る
import { BROWSERS, launch } from './step1.mjs';
const ledger = async (path = '/ledger') => (await fetch(`http://127.0.0.1:8081${path}`)).json();
const rows = [];
for (const [name, type, prefs] of BROWSERS.filter(([n]) => !n.includes('Playwright の既定'))) {
  const browser = await launch(type, prefs);
  const row = { browser: name };
  for (const v of ['1', '2', '3']) {
    const context = await browser.newContext({ ignoreHTTPSErrors: true });
    const page = await context.newPage();
    await page.goto(`https://media.test/posts/beans/?v=${v}`);
    const before = new Set(Object.keys((await ledger()).clicks));
    await Promise.all([page.waitForURL(/shop\.test\/lp/), page.click('#ad')]);
    const added = Object.entries((await ledger()).clicks).find(([k]) => !before.has(k));
    row[{ 1: '(1) rel なし', 2: '(2) sponsored', 3: '(3) sponsored noreferrer' }[v]] = added?.[1].referer ?? 'なし';
    await context.close();
  }
  rows.push(row);
  await browser.close();
}
console.table(rows);
