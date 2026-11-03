// メインスレッドを止めながらスクロールし、画面に出たフレームから「スクロール位置」と「読んだ量のバーの長さ」を読んで比べる
// URL=http://localhost:8050/gsap.html BLOCK=300 node step4-block.mjs（BLOCK=0 で止めない。500ms ごとに BLOCK ms 空回りする）
// JS はメインスレッドが止まると値を読めないので、合成スレッドが出した絵（CDP の screencast）から読む
import { chromium } from 'playwright';
import { PNG } from 'pngjs';

const url = process.env.URL ?? 'http://localhost:8050/css.html';
const block = Number(process.env.BLOCK ?? 300);
const W = 1280, H = 800, ROW = 400; // 帯を読む画面の行

const browser = await chromium.launch({ headless: !process.env.HEADED });
const page = await browser.newPage({ viewport: { width: W, height: H } });
await page.addInitScript(() => {
  const m = (window.__m = { frames: [], longtasks: 0, recording: false });
  new PerformanceObserver((l) => { if (m.recording) m.longtasks += l.getEntries().length; }).observe({ type: 'longtask' });
  const loop = (t) => { if (m.recording) m.frames.push(t); requestAnimationFrame(loop); };
  requestAnimationFrame(loop);
});
await page.goto(url, { waitUntil: 'load' });
await page.waitForTimeout(500);

// 左端に、ページの上からの位置を色で書いた帯を置く。x 0〜4 は R でページ全体（粗い）、x 4〜8 は G で 256px ごと（細かい）
const docH = await page.evaluate(() => {
  const h = document.documentElement.scrollHeight;
  const ruler = (left, bg) => Object.assign(document.body.appendChild(document.createElement('div')).style,
    { position: 'absolute', top: 0, left, width: '4px', height: h + 'px', zIndex: 20, background: bg });
  ruler('0px', 'linear-gradient(rgb(0,0,0), rgb(255,0,0))');
  ruler('4px', 'repeating-linear-gradient(rgb(0,0,0) 0px, rgb(0,255,0) 256px)');
  return h;
});
const maxScroll = docH - H;

const frames = [];
const cdp = await page.context().newCDPSession(page);
cdp.on('Page.screencastFrame', ({ data, metadata, sessionId }) => {
  frames.push({ t: metadata.timestamp, png: Buffer.from(data, 'base64') });
  cdp.send('Page.screencastFrameAck', { sessionId }).catch(() => {});
});
await cdp.send('Page.startScreencast', { format: 'png', maxWidth: W, maxHeight: H, everyNthFrame: 1 });

await page.mouse.move(640, 400);
await page.evaluate((block) => {
  window.__m.recording = true;
  // 500ms ごとに block ms、メインスレッドを空回りさせる（重い JS の処理の代わり）
  if (block) setInterval(() => { const t = performance.now(); while (performance.now() - t < block); }, 500);
}, block);
// 既定: ブラウザの中でスクロールのジェスチャーを作り、普通の入力と同じ道に流す（Chrome の Telemetry がスクロールの滑らかさを
// 測るのと同じ）。2,000px/s で 2,400px 下へ。返事は、ジェスチャーが終わるまで来ない。
// WHEEL=1: CDP のホイールを 50ms ごとに 100px、待たずに送る（Playwright の mouse.wheel は、止めている間は返ってこない）。
// こちらは止めている間はフレームが出ず、溜まったホイールが止めが解けた後にまとめて効く
const wheelLag = [];
if (!process.env.WHEEL) {
  const s = Date.now();
  await cdp.send('Input.synthesizeScrollGesture', { x: 640, y: 400, yDistance: -2400, speed: 2000, gestureSourceType: 'mouse' });
  wheelLag.push(Date.now() - s);
} else {
  for (let i = 0; i < 100; i++) {
    const s = Date.now();
    cdp.send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: 640, y: 400, deltaX: 0, deltaY: i < 50 ? 100 : -100 })
      .then(() => wheelLag.push(Date.now() - s));
    await new Promise((r) => setTimeout(r, 50));
  }
}
await new Promise((r) => setTimeout(r, 500));
await cdp.send('Page.stopScreencast');
const m = await page.evaluate(() => ((window.__m.recording = false), window.__m));
await browser.close();

// フレームごとに、帯からスクロール位置、上端の行からバーの長さを読む
const px = (img, x, y) => { const i = (y * img.width + x) * 4; return img.data.slice(i, i + 3); };
const near = (c, d) => Math.abs(c[0] - d[0]) < 14 && Math.abs(c[1] - d[1]) < 14 && Math.abs(c[2] - d[2]) < 14;
const leaf = [0x7f, 0xa6, 0x6b];
const rows = frames.map(({ t, png }) => {
  const img = PNG.sync.read(png);
  const coarse = (px(img, 1, ROW)[0] / 255) * docH;
  const fine = (px(img, 6, ROW)[1] / 255) * 256;
  const docY = fine + 256 * Math.round((coarse - fine) / 256);
  const scrollY = docY - ROW;
  let x = 10;
  while (x < img.width && near(px(img, x, 1), leaf)) x++;
  const bar = x === 10 ? 0 : x;
  const expected = (Math.max(0, Math.min(maxScroll, scrollY)) / maxScroll) * W;
  return { t, scrollY, bar, err: bar - expected };
});

const used = rows.slice(1);
const abs = used.map((r) => Math.abs(r.err));
const gaps = m.frames.slice(1).map((t, i) => t - m.frames[i]);
const span = (frames.at(-1).t - frames[0].t) || 1;
console.log({
  url, block,
  screencastFps: +(frames.length / span).toFixed(1),
  scrollMax: Math.max(...rows.map((r) => r.scrollY)).toFixed(0),
  errMax: Math.max(...abs).toFixed(0),
  over10px: `${((abs.filter((e) => e > 10).length / abs.length) * 100).toFixed(0)}%`,
  over50px: `${((abs.filter((e) => e > 50).length / abs.length) * 100).toFixed(0)}%`,
  rafFps: +(gaps.length / ((m.frames.at(-1) - m.frames[0]) / 1000)).toFixed(1),
  rafGapMax: +Math.max(...gaps).toFixed(0),
  longtasks: m.longtasks,
  inputAckMax: Math.max(...wheelLag),
});
if (process.env.SERIES) for (const r of rows) console.log(((r.t - rows[0].t) * 1000).toFixed(0), r.scrollY.toFixed(0), r.bar, r.err.toFixed(0));
