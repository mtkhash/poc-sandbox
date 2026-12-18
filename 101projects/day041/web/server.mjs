// server.html を回線の条件ごとに開く（CDP で DevTools と同じ絞り方。速さはバイト/秒）
import { chromium } from 'playwright';
const nets = [
  { name: '絞らない', raw: true },
  { name: '100Mbps・20ms', latency: 20, mbps: 100, raw: true },
  { name: '10Mbps・50ms', latency: 50, mbps: 10 },
  { name: '上り2Mbps・下り10Mbps・100ms', latency: 100, mbps: 10, upMbps: 2 },
];
const browser = await chromium.launch();
for (const n of nets) {
  const page = await browser.newPage();
  page.on('pageerror', (e) => console.error(e));
  if (n.mbps) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Network.enable');
    await cdp.send('Network.emulateNetworkConditions', {
      offline: false, latency: n.latency,
      downloadThroughput: (n.mbps * 1e6) / 8, uploadThroughput: ((n.upMbps ?? n.mbps) * 1e6) / 8,
    });
  }
  await page.goto(`http://localhost:8042/web/server.html${n.raw ? '?raw=1' : ''}`);
  await page.waitForFunction(() => window.result, null, { timeout: 600_000 });
  console.log(n.name, JSON.stringify(await page.evaluate(() => window.result)));
  await page.close();
}
await browser.close();
