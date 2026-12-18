// ステップ5: Lighthouse が見ない「広告の表示」を検査する。ASP のドメインへのリンクに rel="sponsored" があるか、
// そのリンクより前に「PR」「広告」の表示があるか。CI で記事の HTML にかける想定
// node tools/check-disclosure.mjs <URL>...（プロキシ経由で取るため Playwright の Chromium で開く）
import { chromium } from 'playwright';
const ASP = ['asp.test'];
const browser = await chromium.launch({ proxy: { server: 'http://127.0.0.1:8080' } });
const context = await browser.newContext({ ignoreHTTPSErrors: true });
let bad = 0;
for (const url of process.argv.slice(2)) {
  const page = await context.newPage();
  await page.goto(url);
  const r = await page.evaluate((asp) => {
    const links = [...document.querySelectorAll('a[href]')].filter((a) => asp.includes(new URL(a.href).hostname));
    const label = [...document.querySelectorAll('body *')].find((e) => e.children.length === 0 && /(^|\s)(PR|広告)(\s|$)|アフィリエイト広告/.test(e.textContent));
    return links.map((a) => ({
      href: a.href,
      sponsored: (a.rel ?? '').split(/\s+/).includes('sponsored'),
      labelBefore: !!label && !!(label.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING),
    }));
  }, ASP);
  for (const l of r) {
    const ok = l.sponsored && l.labelBefore;
    if (!ok) bad++;
    console.log(ok ? 'OK ' : 'NG ', url, `sponsored=${l.sponsored} 表示が前にある=${l.labelBefore}`);
  }
  await page.close();
}
await browser.close();
process.exit(bad ? 1 : 0);
