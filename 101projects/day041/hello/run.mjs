// Playwright で hello/index.html を開き、結果を出す（3回、毎回キャッシュなし）
import { chromium } from 'playwright';
const browser = await chromium.launch();
for (let i = 0; i < 3; i++) {
  const page = await (await browser.newContext()).newPage();
  await page.goto('http://localhost:8041/hello/');
  await page.waitForFunction(() => window.result);
  console.log(JSON.stringify(await page.evaluate(() => window.result)));
}
await browser.close();
