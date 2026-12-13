// ステップ4: 1 本の記事を 6 通りの書き方で取り、状態コード・記事が返ったか・canonical を見る（B は JS ありの canonical も）
import { chromium } from 'playwright';
const sites = { A: 'http://127.0.0.1:4321', B: 'http://127.0.0.1:4322' };
const variants = ['/posts/water/', '/posts/water', '/posts/water/index.html', '/posts/water/?utm_source=x', '/POSTS/water/', '/posts/nai/'];
const canon = (html) => html.match(/<link rel="canonical" href="([^"]*)"/)?.[1] ?? '';
const browser = await chromium.launch();
const rows = [];
for (const [name, base] of Object.entries(sites)) {
  for (const v of variants) {
    const r = await fetch(base + v, { redirect: 'manual' });
    const html = await r.text();
    const page = await browser.newPage();
    await page.goto(base + v, { waitUntil: 'networkidle' });
    const after = await page.content();
    await page.close();
    rows.push({ site: name, url: v, status: r.status, '記事（JS なし）': html.includes('water-body'), canonical: canon(html).replace(/https:\/\/[^/]+/, ''),
      '記事（JS あり）': after.includes('water-body'), 'canonical（JS あり）': canon(after).replace(/https:\/\/[^/]+/, ''), 'h1（JS あり）': after.match(/<h1>([^<]*)/)?.[1] });
  }
}
console.table(rows);
await browser.close();
