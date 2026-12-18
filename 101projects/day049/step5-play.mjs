// ステップ5: 実際の画面で、自動の操作（左右に動き、ときどき跳ぶ）で遊び、入力の記録と結果を rec-N.json に保存する
import { chromium } from 'playwright';
import { writeFileSync } from 'node:fs';

const name = process.env.OUT ?? 'rec-1.json';
const browser = await chromium.launch({ headless: false });
const page = await browser.newPage();
await page.goto('http://localhost:8049/');
await page.waitForTimeout(500);
await page.keyboard.press('KeyR'); // 記録の始まりをそろえる
const kb = page.keyboard;
let dir = null;
const until = Date.now() + 60000;
while (!(await page.evaluate(() => window.final)) && Date.now() < until) {
  const r = Math.random();
  if (r < 0.3) {
    if (dir) await kb.up(dir);
    dir = Math.random() < 0.5 ? 'ArrowLeft' : 'ArrowRight';
    await kb.down(dir);
  } else if (r < 0.75) {
    await kb.press('Space', { delay: 30 + Math.random() * 80 });
  }
  await page.waitForTimeout(80 + Math.random() * 250);
}
if (dir) await kb.up(dir);
await page.waitForTimeout(100);
const out = await page.evaluate(() => ({ rec: window.rec, final: window.final, perf: window.perf }));
writeFileSync(name, JSON.stringify(out));
const { perf } = out;
console.log(JSON.stringify({
  final: out.final, steps: out.rec.steps.length, times: out.rec.times.length,
  updateMs: +(perf.updateMs / perf.updates).toFixed(4), frameMs: +(perf.frameMs / perf.frames).toFixed(3),
}));
await browser.close();
