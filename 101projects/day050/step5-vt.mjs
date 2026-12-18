// 一覧（css.html）のカードを押して詳細ページへ移り、ページをまたぐ View Transition の中身を記録する
// node step5-vt.mjs（NONAME=1 名前なし・DUP=1 同じ名前を2つ・REDUCE=1 動きを減らす設定・SHOT=img/step5.jpg 途中で止めて撮る・TRACE=1 合成を調べる）
import { chromium } from 'playwright';

const env = process.env;
const browser = await chromium.launch({ headless: !env.HEADED });
const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, reducedMotion: env.REDUCE ? 'reduce' : 'no-preference' });
const errors = [];
page.on('console', (m) => m.type() !== 'log' && errors.push(m.text()));

await page.addInitScript(({ noname, shot }) => {
  // 名前なし: 読み込みの後に body の中の名前を消す（旧ページで消えれば、対応づけは起きない）。* にすると :root の既定の名前 root も消え、クロスフェードも起きない
  if (noname) addEventListener('DOMContentLoaded', () => (document.head.appendChild(document.createElement('style')).textContent = 'body * { view-transition-name: none !important; }'));
  // 旧ページ: 移る直前。遷移があるかを次のページに渡す
  addEventListener('pageswap', (e) => sessionStorage.setItem('swap', JSON.stringify({ vt: !!e.viewTransition, t: Date.now() })));
  // 新ページ: 最初の描画の前
  addEventListener('pagereveal', (e) => {
    const v = (window.__vt = { swap: JSON.parse(sessionStorage.getItem('swap') ?? 'null'), vt: !!e.viewTransition, reveal: Date.now() });
    new PerformanceObserver((l) => (v.lcp = { t: l.getEntries().at(-1).startTime, el: l.getEntries().at(-1).element?.tagName }))
      .observe({ type: 'largest-contentful-paint', buffered: true });
    if (!e.viewTransition) return;
    e.viewTransition.ready.then(() => {
      v.ready = Date.now();
      v.anims = document.getAnimations().map((a) => {
        const kf = a.effect.getKeyframes();
        const props = [...new Set(kf.flatMap((k) => Object.keys(k)))].filter((k) => !['offset', 'computedOffset', 'easing', 'composite'].includes(k));
        return { pseudo: a.effect.pseudoElement, name: a.animationName, ms: a.effect.getComputedTiming().duration, props: props.join(',') };
      });
      if (shot) for (const a of document.getAnimations()) { a.pause(); a.currentTime = a.effect.getComputedTiming().duration / 2; }
    });
    e.viewTransition.finished.then(() => (v.finished = Date.now()));
  });
}, { noname: !!env.NONAME, shot: !!env.SHOT });

await page.goto('http://localhost:8050/css.html#teas');
await page.waitForTimeout(500);
if (env.DUP) await page.evaluate(() => (document.querySelector('.hojicha .swatch').style.viewTransitionName = 'tea-sencha'));

if (env.TRACE) await browser.startTracing(page, { categories: ['devtools.timeline', 'blink.animations'] });
await page.click('.sencha');
await page.waitForURL('**/tea/sencha.html');
await page.waitForFunction(() => window.__vt && (!window.__vt.vt || window.__vt.finished || window.__vt.anims), null, { polling: 100 });
if (env.SHOT) {
  await page.waitForTimeout(100);
  await page.screenshot({ path: env.SHOT, type: 'jpeg', quality: 80 });
} else {
  await page.waitForFunction(() => !window.__vt.vt || window.__vt.finished, null, { polling: 50 }).catch(() => {});
  await page.waitForTimeout(300);
}
const v = await page.evaluate(() => window.__vt);

console.log({
  pageswapVT: v.swap?.vt, pagerevealVT: v.vt,
  swapToReveal: v.swap ? v.reveal - v.swap.t : null,
  revealToFinished: v.finished ? v.finished - v.reveal : null,
  lcp: v.lcp && `${v.lcp.t.toFixed(0)}ms ${v.lcp.el}`,
  errors,
});
if (v.anims) console.table(v.anims);

if (env.TRACE) {
  const events = JSON.parse(await browser.stopTracing()).traceEvents.filter((e) => e.name === 'Animation');
  const byId = {};
  for (const e of events) Object.assign((byId[e.id2?.local ?? e.id] ??= {}), e.args?.data ?? {});
  console.table(Object.values(byId).map((d) => ({ name: d.displayName, node: d.nodeName, compositeFailed: d.compositeFailed ?? '-', unsupported: d.unsupportedProperties?.join(',') ?? '-' })));
}
await browser.close();
