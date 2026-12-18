// 読み込みの時の、スクリプトの実行時間と、演出の準備ができた時刻（css.html はアニメができた時、gsap.html は ScrollTrigger ができた時）
import { chromium } from 'playwright';

const browser = await chromium.launch();
for (const u of ['index.html', 'css.html', 'gsap.html']) {
  for (let i = 0; i < 3; i++) {
    const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Performance.enable');
    await page.goto(`http://localhost:8050/${u}`, { waitUntil: 'load' });
    await page.waitForFunction(() => document.getAnimations().length > 0 || window.ScrollTrigger?.getAll().length > 0 || !document.querySelector('.progress'), null, { polling: 'raf' }).catch(() => {});
    const ready = await page.evaluate(() => performance.now());
    const m = Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value]));
    const nav = await page.evaluate(() => { const n = performance.getEntriesByType('navigation')[0]; return { dcl: n.domContentLoadedEventEnd, load: n.loadEventEnd }; });
    console.log(u, { scriptMs: +(m.ScriptDuration * 1000).toFixed(1), dcl: +nav.dcl.toFixed(0), load: +nav.load.toFixed(0), ready: +ready.toFixed(0) });
    await page.close();
  }
}
await browser.close();
