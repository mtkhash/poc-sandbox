// index.html に写真を渡し、3つの実装でグレーとぼかしを押して、表示された時間を出す
import { chromium } from 'playwright';
const [file] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage();
page.on('pageerror', (e) => console.error(e));
await page.goto('http://localhost:8041/web/');
await page.setInputFiles('#file', file);
await page.waitForFunction(() => document.getElementById('c').width > 300);
for (const impl of ['js', 'rust', 'go']) {
  await page.selectOption('#impl', impl);
  for (const op of ['gray', 'blur']) {
    await page.click('#reset');
    await page.click(`#${op}`);
    console.log(await page.textContent('#msg'));
  }
}
await page.click('#reset');
await page.selectOption('#impl', 'rust');
await page.click('#blur');
await page.locator('#c').screenshot({ path: new URL('../out-demo.png', import.meta.url).pathname });
await browser.close();
