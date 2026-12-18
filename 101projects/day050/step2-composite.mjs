// トレースの Animation の記録から、合成スレッドで動かせなかったアニメ（compositeFailed）を探す
// URL=http://localhost:8050/css.html node step2-composite.mjs（CONTROL=1 で left と transform を動かす比べる用のページ）
import { chromium } from 'playwright';

const control = `<style>body{height:4000px} div{position:relative;width:50px;height:50px;background:red;animation:linear both;animation-timeline:scroll()}
#a{animation-name:t} #b{animation-name:l} @keyframes t{to{transform:translateX(300px)}} @keyframes l{to{left:300px}}</style><div id=a></div><div id=b></div>`;
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
await browser.startTracing(page, { categories: ['devtools.timeline', 'blink.animations'] });
if (process.env.CONTROL) await page.setContent(control);
else await page.goto(process.env.URL ?? 'http://localhost:8050/css.html');
await page.mouse.move(640, 400);
for (let i = 0; i < 30; i++) { await page.mouse.wheel(0, 100); await page.waitForTimeout(30); }
const events = JSON.parse(await browser.stopTracing()).traceEvents.filter((e) => e.name === 'Animation');

// 1つのアニメの記録は開始・途中・終わりに分かれているので、id ごとにまとめる
const byId = {};
for (const e of events) Object.assign((byId[e.id2?.local ?? e.id] ??= {}), e.args?.data ?? {});
console.table(Object.values(byId).map((d) => ({ name: d.displayName, node: d.nodeName, compositeFailed: d.compositeFailed ?? '-', unsupported: d.unsupportedProperties?.join(',') ?? '-' })));
await browser.close();
