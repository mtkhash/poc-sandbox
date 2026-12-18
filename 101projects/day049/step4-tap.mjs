// ステップ4: 実際の画面で、10ms のタップを 200 回送り、2つの数え方を比べる
import { chromium } from 'playwright';

const browser = await chromium.launch({ headless: false });
const page = await browser.newPage();
await page.goto('http://localhost:8049/step4.html');
await page.waitForTimeout(500);
for (let i = 0; i < 200; i++) {
  await page.keyboard.press('Space', { delay: Number(process.env.HOLD ?? 10) });
  await page.waitForTimeout(50 + Math.random() * 100);
}
await page.waitForTimeout(200);
const s = await page.evaluate(() => window.stats);
const taps = [...s.taps].sort((a, b) => a - b);
const q = (p) => +taps[Math.floor(p * (taps.length - 1))].toFixed(1);
console.log(JSON.stringify({ hold: Number(process.env.HOLD ?? 10), taps: taps.length, tapMs: { min: q(0), p50: q(0.5), max: q(1) }, byState: s.byState, byQueue: s.byQueue }));
await browser.close();
