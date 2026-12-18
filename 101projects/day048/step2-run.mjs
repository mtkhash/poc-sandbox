// ステップ2 の結果を読み、絵を img/ に保存する
import { chromium } from 'playwright';

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 600 } });
await page.goto('http://localhost:8048/step2.html');
await page.waitForFunction(() => window.result, null, { timeout: 60000 });
console.log(JSON.stringify(await page.evaluate(() => window.result), null, 1));
await page.locator('canvas').screenshot({ path: 'img/step2.png' });
await browser.close();
