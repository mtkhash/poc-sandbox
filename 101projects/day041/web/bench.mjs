// Playwright で bench.html を開いて結果を表にする
import { chromium } from 'playwright';
const browser = await chromium.launch();
const page = await browser.newPage();
page.on('pageerror', (e) => console.error(e));
await page.goto(`http://localhost:8041/web/${process.argv[2] ?? 'bench.html'}`);
await page.waitForFunction(() => window.result, null, { timeout: 300_000 });
const r = await page.evaluate(() => window.result);
if (r.rows) { console.table(r.rows); console.log(r.notes); } else console.table(r);
await browser.close();
