// ステップ1: 見えている時の dt のばらつき（実際の画面で 10 秒）
import { chromium } from 'playwright';

const browser = await chromium.launch({ headless: false });
const page = await browser.newPage();
await page.goto(`http://localhost:8049/step1.html${process.env.Q ?? ''}`);
await page.waitForTimeout(1000);
await page.evaluate(() => (window.stats.dts.length = 0));
await page.waitForTimeout(10000);
const dts = await page.evaluate(() => window.stats.dts);
const s = [...dts].sort((a, b) => a - b);
const q = (p) => +s[Math.floor(p * (s.length - 1))].toFixed(2);
const mean = dts.reduce((a, b) => a + b, 0) / dts.length;
console.log(JSON.stringify({
  n: dts.length, mean: +mean.toFixed(3), min: q(0), p1: q(0.01), p50: q(0.5), p99: q(0.99), max: q(1),
  outside1ms: dts.filter((d) => Math.abs(d - 16.667) > 1).length,
  peakY: await page.evaluate(() => Math.round(window.stats.peak)),
  fell: await page.evaluate(() => window.stats.fell),
}));
await browser.close();
