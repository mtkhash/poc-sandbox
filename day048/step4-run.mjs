// ステップ4: fps と noise の時間を測り、点を止めて 10 秒薄めた後に残る跡を数える
import { chromium } from 'playwright';

const url = process.env.URL ?? 'http://localhost:8048/';
const browser = await chromium.launch({ headless: !process.env.HEADED });
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
await page.goto(url);
await page.waitForFunction(() => window.stats?.frames > 30);
const get = () => page.evaluate(() => ({ ...window.stats, t: performance.now() }));
const a = await get();
await page.waitForTimeout(5000);
const b = await get();
const f = b.frames - a.frames;
await page.screenshot({ path: 'img/step4.jpg' });
await page.evaluate(() => (window.particlesOn = false));
await page.waitForTimeout(10000);
const r = await page.evaluate(() => ({ ...window.residue(), frames: window.stats.frames }));
console.log('frames', b.frames, '->', r.frames);
const nsPer3dNoise = await page.evaluate(() => {
  let s = 0;
  const t0 = performance.now();
  for (let i = 0; i < 2e6; i++) s += noise(i * 0.003, i * 0.002, 0.5);
  window.sink = s;
  return +(((performance.now() - t0) * 1e6) / 2e6).toFixed(1);
});
console.log(JSON.stringify({
  fps: +(f / ((b.t - a.t) / 1000)).toFixed(1),
  drawMs: +((b.drawMs - a.drawMs) / f).toFixed(2),
  noiseLoopMs: +((b.noiseMs - a.noiseMs) / f).toFixed(2),
  nsPer3dNoise,
  residue: { max: r.max, dirtyRatio: r.dirtyRatio, hist: Object.fromEntries(Object.entries(r.hist).filter(([k]) => k > 0)) },
}));
await browser.close();
