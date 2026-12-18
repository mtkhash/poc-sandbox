// ページの LCP・CLS と、5秒間ホイールでスクロールした間の fps・long task・メインスレッドの仕事を測る
// URL=http://localhost:8050/ HEADED=1 node measure.mjs（IDLE=1 でスクロールせず5秒待つ）
import { chromium } from 'playwright';

const url = process.env.URL ?? 'http://localhost:8050/';
const browser = await chromium.launch({ headless: !process.env.HEADED });
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });

// 読み込みの前から LCP・CLS・long task・rAF の間隔を記録する
await page.addInitScript(() => {
  const m = (window.__m = { lcp: null, cls: 0, longtasks: [], frames: [], recording: false, scrollMax: 0 });
  addEventListener('scroll', () => (m.scrollMax = Math.max(m.scrollMax, scrollY)), { passive: true });
  new PerformanceObserver((l) => {
    const e = l.getEntries().at(-1);
    m.lcp = { t: e.startTime, el: e.element?.tagName + (e.element?.className ? '.' + e.element.className : '') };
  }).observe({ type: 'largest-contentful-paint', buffered: true });
  new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) m.cls += e.value; })
    .observe({ type: 'layout-shift', buffered: true });
  new PerformanceObserver((l) => { for (const e of l.getEntries()) if (m.recording) m.longtasks.push(e.duration); })
    .observe({ type: 'longtask' });
  const loop = (t) => { if (m.recording) m.frames.push(t); requestAnimationFrame(loop); };
  requestAnimationFrame(loop);
});

const res = await page.goto(url, { waitUntil: 'load' });
const html = (await res.body()).length;
await page.waitForTimeout(1000);

const cdp = await page.context().newCDPSession(page);
await cdp.send('Performance.enable');
const metrics = async () => Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value]));

await page.mouse.move(640, 400);
const before = await metrics();
await page.evaluate(() => (window.__m.recording = true));
// 5秒: 50ms ごとに 100px ずつ下へ 2.5秒、上へ 2.5秒
const t0 = Date.now();
while (Date.now() - t0 < 5000) {
  if (!process.env.IDLE) await page.mouse.wheel(0, Date.now() - t0 < 2500 ? 100 : -100);
  await page.waitForTimeout(50);
}
await page.evaluate(() => (window.__m.recording = false));
const after = await metrics();
const m = await page.evaluate(() => window.__m);

const gaps = m.frames.slice(1).map((t, i) => t - m.frames[i]);
const ms = (k) => ((after[k] - before[k]) * 1000).toFixed(1);
console.log({
  url,
  htmlBytes: html,
  lcp: `${m.lcp?.t.toFixed(0)}ms ${m.lcp?.el}`,
  cls: +m.cls.toFixed(4),
  fps: +(gaps.length / ((m.frames.at(-1) - m.frames[0]) / 1000)).toFixed(1),
  frameGapMax: +Math.max(...gaps).toFixed(1),
  scrollMax: m.scrollMax,
  longtasks: m.longtasks.length,
  mainThreadMs: { task: ms('TaskDuration'), script: ms('ScriptDuration'), style: ms('RecalcStyleDuration'), layout: ms('LayoutDuration') },
});
await browser.close();
