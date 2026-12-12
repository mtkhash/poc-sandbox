// 文字の演出を測る（day80 ステップ4）
// MODE=anim: 2秒のスタイルの再計算・レイアウトの回数と時間、トレースの compositeFailed（ANIM=wght|scale|none、SVG=1）
// MODE=ax  : 見出しと一文の、アクセシビリティツリーでの名前・innerText（SPLIT=naive|gsap）
// MODE=cls : 遅い 4G で、フォントが差し替わる時の CLS（FONT=adjust）。FIT=1 で Georgia と Fraunces の幅の比を出す
import { chromium } from 'playwright';

const mode = process.env.MODE ?? 'anim';
const q = new URLSearchParams();
for (const k of ['anim', 'split', 'font', 'svg']) if (process.env[k.toUpperCase()]) q.set(k, process.env[k.toUpperCase()]);
const url = `http://localhost:8080/text/text.html?${q}`;
const browser = await chromium.launch({ headless: false });
const runs = Number(process.env.RUNS ?? 1);
for (let i = 0; i < runs; i++) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);

  if (mode === 'anim') {
    await page.goto(url, { waitUntil: 'load' });
    await page.waitForTimeout(1500);
    await cdp.send('Performance.enable');
    const m = async () => Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value]));
    await browser.startTracing(page, { categories: ['devtools.timeline', 'blink.animations'] });
    const a = await m();
    await page.waitForTimeout(2000);
    const b = await m();
    const events = JSON.parse(await browser.stopTracing()).traceEvents;
    const byId = {};
    for (const e of events.filter((e) => e.name === 'Animation')) Object.assign((byId[e.id2?.local ?? e.id] ??= {}), e.args?.data ?? {});
    const paints = events.filter((e) => e.name === 'Paint' && e.ph === 'X').length;
    const d = (k) => +(b[k] - a[k]).toFixed(k.endsWith('Duration') ? 4 : 0);
    console.log(q.toString() || '(none)', {
      recalcCount: d('RecalcStyleCount'), recalcMs: +(d('RecalcStyleDuration') * 1000).toFixed(1),
      layoutCount: d('LayoutCount'), layoutMs: +(d('LayoutDuration') * 1000).toFixed(1), paints,
      animations: Object.values(byId).map((x) => `${x.displayName ?? x.name}:${x.compositeFailed ?? 'ok'}${x.unsupportedProperties ? '(' + x.unsupportedProperties + ')' : ''}`).join(' '),
    });
  }

  if (mode === 'ax') {
    await page.goto(url, { waitUntil: 'load' });
    await page.waitForTimeout(1500);
    const { nodes } = await cdp.send('Accessibility.getFullAXTree');
    const heading = nodes.find((n) => n.role?.value === 'heading');
    const para = nodes.find((n) => n.role?.value === 'paragraph' && !n.ignored);
    const kids = (n) => (n.childIds ?? []).map((id) => nodes.find((x) => x.nodeId === id)).filter((x) => x && !x.ignored);
    console.log(q.toString() || '(none)', {
      headingName: JSON.stringify(heading?.name?.value),
      headingChildren: kids(heading).map((k) => `${k.role.value}:${k.name?.value ?? ''}`).join(' | '),
      paragraphChildren: kids(para).length,
      innerText: JSON.stringify(await page.locator('h1').innerText()),
      ariaSnapshot: (await page.locator('.text').ariaSnapshot()).replace(/\n/g, ' / '),
    });
  }

  if (mode === 'cls') {
    if (process.env.FIT) {
      await page.goto(url, { waitUntil: 'load' });
      await page.evaluate(() => document.fonts.ready);
      const w = await page.evaluate(() => {
        const h = document.querySelector('h1');
        const r = (f) => { h.style.fontFamily = f; return h.getBoundingClientRect().width; };
        const s = document.createElement('span'); s.textContent = 'NAGI'; h.textContent = ''; h.append(s); h.style.display = 'inline-block';
        return { fraunces: r("'Fraunces Variable'"), georgia: r('Georgia') };
      });
      console.log(w, 'ratio', (w.fraunces / w.georgia * 100).toFixed(1) + '%');
    } else {
      await cdp.send('Network.emulateNetworkConditions', { offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8 });
      await page.addInitScript(() => {
        window.__shifts = [];
        new PerformanceObserver((l) => { for (const e of l.getEntries()) window.__shifts.push({ t: Math.round(e.startTime), v: +e.value.toFixed(4), src: e.sources.map((s) => s.node?.nodeName ?? '?').join(',') }); })
          .observe({ type: 'layout-shift', buffered: true });
        new PerformanceObserver((l) => { const e = l.getEntries().at(-1); window.__lcp = Math.round(e.startTime); }).observe({ type: 'largest-contentful-paint', buffered: true });
      });
      await page.goto(url, { waitUntil: 'load' });
      await page.waitForTimeout(1500);
      const r = await page.evaluate(() => ({
        shifts: window.__shifts, lcp: window.__lcp,
        font: Math.round(performance.getEntriesByType('resource').find((e) => e.name.includes('fraunces'))?.responseEnd ?? -1),
      }));
      console.log(q.toString() || '(none)', 'cls', r.shifts.reduce((a, s) => a + s.v, 0).toFixed(4), 'lcp', r.lcp, 'fontEnd', r.font, JSON.stringify(r.shifts));
    }
  }
  await ctx.close();
}
await browser.close();
