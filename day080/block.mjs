// 500ms ごとに 300ms メインスレッドを止め、画面に出たフレームを CDP の screencast で数える（day50 の step4-block と同じ考え。day80 ステップ3）
// URL=... [BLOCK=300] node block.mjs
import { chromium } from 'playwright';

const url = process.env.URL;
const block = Number(process.env.BLOCK ?? 300);
const browser = await chromium.launch({ headless: false });
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
await page.goto(url, { waitUntil: 'load' });
await page.waitForTimeout(1500);
const cdp = await page.context().newCDPSession(page);
const frames = [];
cdp.on('Page.screencastFrame', ({ data, metadata, sessionId }) => {
  frames.push({ t: metadata.timestamp * 1000, data });
  cdp.send('Page.screencastFrameAck', { sessionId }).catch(() => {});
});
// 止める係: 500ms ごとに block ms 空回りし、止めた区間をページの時計で記録する
await page.evaluate((block) => {
  window.__blocks = [];
  if (block) setInterval(() => { const s = performance.timeOrigin + performance.now(); while (performance.now() + performance.timeOrigin - s < block); window.__blocks.push([s, s + block]); }, 500);
}, block);
await cdp.send('Page.startScreencast', { format: 'jpeg', quality: 50, maxWidth: 640, maxHeight: 400, everyNthFrame: 1 });
await page.waitForTimeout(3000);
await cdp.send('Page.stopScreencast');
const blocks = await page.evaluate(() => window.__blocks);
await browser.close();

// 前と違う絵だけを数える（同じ絵が続いた間は「止まって見えた」）
const changed = frames.filter((f, i) => i === 0 || f.data !== frames[i - 1].data);
const gaps = changed.slice(1).map((f, i) => f.t - changed[i].t);
const inBlock = changed.filter((f) => blocks.some(([s, e]) => f.t > s + 20 && f.t < e)).length;
const blockMs = blocks.reduce((a, [s, e]) => a + e - s - 20, 0);
console.log({
  url, block,
  changedFrames: changed.length,
  fps: +(changed.length / 3).toFixed(1),
  maxGapMs: Math.round(Math.max(...gaps)),
  framesInsideBlocks: inBlock,
  fpsInsideBlocks: blockMs ? +((inBlock / blockMs) * 1000).toFixed(1) : '-',
});
