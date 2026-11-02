// 遅い回線（約 1.6Mbps・往復 150ms）で、LCP と setup が呼ばれた時刻を比べる
import { chromium } from 'playwright';

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
const cdp = await page.context().newCDPSession(page);
await cdp.send('Network.emulateNetworkConditions', {
  offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8,
});
await page.goto(process.env.URL ?? 'http://localhost:8048/');
await page.waitForFunction(() => window.setupAt, null, { timeout: 60000 });
console.log(JSON.stringify(await page.evaluate(() => new Promise((ok) => {
  new PerformanceObserver((l) => {
    const e = l.getEntries().at(-1);
    ok({ lcpMs: Math.round(e.startTime), lcpEl: e.element?.tagName, fcpMs: Math.round(performance.getEntriesByName('first-contentful-paint')[0]?.startTime), setupAt: Math.round(window.setupAt) });
  }).observe({ type: 'largest-contentful-paint', buffered: true });
}))));
await browser.close();
