// スクロール位置ごとに、演出を付けた要素の opacity と translateY を読む（REDUCE=1 で動きを減らす設定）
// URL=http://localhost:8050/css.html node step2-check.mjs
import { chromium } from 'playwright';

const url = process.env.URL ?? 'http://localhost:8050/css.html';
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, reducedMotion: process.env.REDUCE ? 'reduce' : 'no-preference' });
await page.goto(url);

const anims = await page.evaluate(() => document.getAnimations().map((a) => a.timeline?.constructor.name));
console.log('アニメーションの数', anims.length, [...new Set(anims)]);

const targets = { progress: '.progress', h1: '.hero h1', story1: '.story p', card1: '.teas li', far: '.layers .far' };
const rows = [];
for (const y of [0, 400, 800, 1200, 1600, 2000, 2400, 2800]) {
  await page.evaluate((y) => scrollTo(0, y), y);
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const v = await page.evaluate((targets) => Object.fromEntries(Object.entries(targets).map(([k, sel]) => {
    const s = getComputedStyle(document.querySelector(sel));
    const m = new DOMMatrix(s.transform === 'none' ? undefined : s.transform);
    const t = k === 'progress' ? `sx ${m.a.toFixed(2)}` : `${(+s.opacity).toFixed(2)} / ${m.f.toFixed(0)}px`;
    return [k, t];
  })), targets);
  rows.push({ scrollY: await page.evaluate(() => scrollY), ...v });
}
console.table(rows);
if (process.env.SHOT) {
  await page.evaluate(() => scrollTo(0, 1500));
  await page.waitForTimeout(100);
  await page.screenshot({ path: process.env.SHOT, type: 'jpeg', quality: 80 });
}
await browser.close();
