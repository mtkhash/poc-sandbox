// 読み込み（FCP・LCP・スクリプトの開始・canvas の最初の絵）と、その後の fps・long task を測る（day80）
// URL=http://localhost:8080/three/three.html RUNS=5 [NET=4g] [CPU=4] [HEADLESS=1] node measure.mjs
import { chromium } from 'playwright';

const url = process.env.URL ?? 'http://localhost:8080/index/index.html';
const runs = Number(process.env.RUNS ?? 5);
const browser = await chromium.launch({ headless: !!process.env.HEADLESS });
const rows = [];
// 1回目はブラウザが冷えていて遅いので捨てる
for (let i = -1; i < runs; i++) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: Number(process.env.DPR ?? 2) });
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);
  // 遅い回線: 往復 150ms・下り 1.6Mbps（Lighthouse の「遅い 4G」と同じ値）
  if (process.env.NET === '4g') await cdp.send('Network.emulateNetworkConditions', { offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8 });
  if (process.env.CPU) await cdp.send('Emulation.setCPUThrottlingRate', { rate: Number(process.env.CPU) });
  await page.addInitScript(() => {
    const m = (window.__m = { lcp: null, fcp: null, cls: 0, longtasks: [], frames: [] });
    new PerformanceObserver((l) => { const e = l.getEntries().at(-1); m.lcp = { t: e.startTime, el: e.element?.tagName }; })
      .observe({ type: 'largest-contentful-paint', buffered: true });
    new PerformanceObserver((l) => { for (const e of l.getEntries()) if (e.name === 'first-contentful-paint') m.fcp = e.startTime; })
      .observe({ type: 'paint', buffered: true });
    new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) m.cls += e.value; })
      .observe({ type: 'layout-shift', buffered: true });
    new PerformanceObserver((l) => { for (const e of l.getEntries()) m.longtasks.push([Math.round(e.startTime), Math.round(e.duration)]); })
      .observe({ type: 'longtask', buffered: true });
    const loop = (t) => { m.frames.push(t); requestAnimationFrame(loop); };
    requestAnimationFrame(loop);
  });
  await page.goto(url, { waitUntil: 'load' });
  await cdp.send('Performance.enable');
  const metrics = async () => Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value]));
  await page.waitForTimeout(1000 * (Number(process.env.CPU) || 1));
  const before = await metrics();
  await page.waitForTimeout(2000);
  const after = await metrics();
  // 1秒あたりのメインスレッドの仕事（ms）
  const busy = ((after.TaskDuration - before.TaskDuration) / (after.Timestamp - before.Timestamp)) * 1000;
  const r = await page.evaluate(() => {
    const m = window.__m;
    // 最後の 2 秒の fps
    const end = m.frames.at(-1), f = m.frames.filter((t) => t > end - 2000);
    const gl = document.querySelector('canvas')?.getContext('webgl2');
    const info = gl?.getExtension('WEBGL_debug_renderer_info');
    return {
      fcp: m.fcp, lcp: m.lcp?.t, lcpEl: m.lcp?.el, cls: m.cls, mark: window.__mark ?? {},
      fps: (f.length - 1) / ((f.at(-1) - f[0]) / 1000), longtasks: m.longtasks,
      work: window.__work ? [...window.__work].slice(-60).sort((a, b) => a - b)[30] : null,
      gpu: info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : '-',
    };
  });
  r.busy = busy;
  if (i >= 0) rows.push(r);
  await ctx.close();
}
await browser.close();
const f = (x) => (x == null ? '-' : Math.round(x));
console.log(url, process.env.NET ?? '', process.env.CPU ? `cpu x${process.env.CPU}` : '', `gpu=${rows[0].gpu}`);
for (const r of rows) console.log(`fcp ${f(r.fcp)} lcp ${f(r.lcp)} ${r.lcpEl} cls ${r.cls.toFixed(3)} script ${f(r.mark.scriptStart)} frame1 ${f(r.mark.firstFrame)} fps ${r.fps.toFixed(1)} work ${r.work?.toFixed(2) ?? '-'} busy ${r.busy.toFixed(0)}ms/s long ${JSON.stringify(r.longtasks)}`);
const med = (k) => { const v = rows.map(k).filter((x) => x != null).sort((a, b) => a - b); return v.length ? Math.round(v[v.length >> 1]) : '-'; };
console.log(`median: fcp ${med((r) => r.fcp)} lcp ${med((r) => r.lcp)} script ${med((r) => r.mark.scriptStart)} frame1 ${med((r) => r.mark.firstFrame)} fps ${med((r) => r.fps)} busy ${med((r) => r.busy)}ms/s work ${rows.map((r) => r.work).filter((x) => x != null).sort((a, b) => a - b)[rows.length >> 1]?.toFixed(2) ?? '-'}`);
