// memlimit.html を実装ごとに新しいページで開き、Go が落ちた時の出力も拾う
import { chromium } from 'playwright';
const browser = await chromium.launch();
for (const impl of process.argv.slice(2).length ? process.argv.slice(2) : ['raw', 'rust', 'rust2', 'go']) {
  const page = await browser.newPage();
  page.on('console', (m) => /out of memory|exit code|panicked/.test(m.text()) && console.log(`  [${impl} console.${m.type()}] ${m.text().split('\n').slice(0, 3).join(' / ').slice(0, 160)}`));
  page.on('pageerror', (e) => console.log(`  [${impl} pageerror] ${String(e).slice(0, 120)}`));
  await page.goto(`http://localhost:8041/web/memlimit.html?impl=${impl}`);
  await page.waitForFunction(() => window.result, null, { timeout: 120_000 });
  await page.waitForTimeout(500);
  console.log(impl);
  console.table(await page.evaluate(() => window.result));
  await page.close();
}
await browser.close();
