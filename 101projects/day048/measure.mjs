// 5秒間の fps と draw の平均時間を測る。HEADED=1 で実際の画面に出す
import { chromium } from 'playwright';

const url = process.env.URL ?? 'http://localhost:8048/';
const browser = await chromium.launch({ headless: !process.env.HEADED });
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
await page.goto(url);
await page.waitForFunction(() => window.stats?.frames > 30);
const a = await page.evaluate(() => ({ f: window.stats.frames, ms: window.stats.drawMs, t: performance.now() }));
await page.waitForTimeout(5000);
const b = await page.evaluate(() => ({ f: window.stats.frames, ms: window.stats.drawMs, t: performance.now() }));
const nav = await page.evaluate(() => {
  const p5 = performance.getEntriesByType('resource').find((r) => r.name.includes('p5.min.js'));
  return { p5Ms: p5 && Math.round(p5.duration), setupAt: Math.round(window.setupAt) };
});
const frames = b.f - a.f;
console.log(JSON.stringify({
  headed: !!process.env.HEADED,
  fps: +(frames / ((b.t - a.t) / 1000)).toFixed(1),
  drawMs: +((b.ms - a.ms) / frames).toFixed(3),
  ...nav,
}));
await browser.close();
