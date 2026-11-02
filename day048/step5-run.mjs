// ステップ5: 状態ごとに 5 秒間の Chrome 全体の CPU 時間と draw の回数を測る（実際の画面）。
// 隠れたタブは Playwright では測れない（ページが常に visible のまま）ので step5-hidden.mjs で測る
import { chromium } from 'playwright';
import { execSync } from 'node:child_process';

// Playwright の Chromium のプロセス（ブラウザ・描画・GPU）の CPU 時間の合計（秒）
const cpu = () =>
  execSync('ps -axo time=,command= | grep ms-playwright | grep -v grep', { encoding: 'utf8' })
    .trim().split('\n')
    .map((l) => l.trim().split(/\s+/)[0].split(':').map(Number))
    .reduce((s, t) => s + t.reduce((a, b) => a * 60 + b), 0);

const browser = await chromium.launch({ headless: false });
async function run(name, { url = 'http://localhost:8048/', reducedMotion = 'no-preference' } = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2, reducedMotion });
  const page = await ctx.newPage();
  await page.goto(url);
  await page.waitForTimeout(2000);
  const frames = () => page.evaluate(() => window.stats?.frames ?? 0);
  const f0 = await frames();
  const c0 = cpu();
  await page.waitForTimeout(5000);
  const c1 = cpu();
  const canvas = await page.evaluate(() => { const c = document.querySelector('canvas'); return c && `${c.width}x${c.height}`; });
  console.log(JSON.stringify({ name, cpuPct: Math.round(((c1 - c0) / 5) * 100), draws: (await frames()) - f0, canvas }));
  await ctx.close();
}
await run('density2');
await run('density1', { url: 'http://localhost:8048/?density=1' });
await run('reduce', { reducedMotion: 'reduce' });
await run('blank', { url: 'about:blank' }); // 何も動かない時の Chrome
await browser.close();
