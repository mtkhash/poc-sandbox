// ステップ5: 同じ調査を Grafana / Kibana の画面で行い、裏のクエリの本数と時間を測る。Playwright は day50 のもの
// node step5.mjs grafana <from ISO> <to ISO>  /  node step5.mjs kibana <from ISO> <to ISO>
import { chromium } from '../day050/node_modules/playwright/index.mjs';
const [ui, from, to] = process.argv.slice(2);
const TRACE = '226f6b321d25f777833e0185301cd463';

const grafana = (expr) => `http://localhost:3053/explore?schemaVersion=1&orgId=1&panes=${encodeURIComponent(JSON.stringify({ a: { datasource: 'loki', queries: [{ refId: 'A', expr, queryType: 'range', editorMode: 'code', datasource: { type: 'loki', uid: 'loki' } }], range: { from, to } } }))}`;
const kq = (s) => s.replace(/'/g, "!'");
const kibana = (query) => `http://localhost:5653/app/discover#/?_g=(time:(from:'${from}',to:'${to}'))&_a=(dataSource:(dataViewId:day53,type:dataView),query:(language:kuery,query:'${kq(query)}'))`;

const CASES = ui === 'grafana' ? [
  ['warm', '全サービスの 5xx', grafana('{service_name=~".+"} | http_status >= 500')],
  ['1', '全サービスの 5xx', grafana('{service_name=~".+"} | http_status >= 500')],
  ['1b', 'service で絞る', grafana('{service_name="mailer"} | http_status >= 500')],
  ['2', 'trace_id', grafana(`{service_name=~".+"} | trace_id = "${TRACE}"`)],
  ['2b', 'trace_id を service で絞る', grafana(`{service_name="auth"} | trace_id = "${TRACE}"`)],
] : [
  ['warm', '全サービスの 5xx', kibana('attributes.http.status >= 500')],
  ['1', '全サービスの 5xx', kibana('attributes.http.status >= 500')],
  ['1b', 'service で絞る', kibana('resource.attributes.service.name : "mailer" and attributes.http.status >= 500')],
  ['2', 'trace_id', kibana(`trace_id : "${TRACE}"`)],
  ['2b', 'trace_id を service で絞る', kibana(`resource.attributes.service.name : "auth" and trace_id : "${TRACE}"`)],
];
const isData = ui === 'grafana' ? (u) => u.includes('/api/ds/query') : (u) => /\/internal\/(search|bsearch)/.test(u);

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
for (const [id, name, url] of CASES) {
  // 別の画面を挟んで、毎回読み直させる
  await page.goto('about:blank');
  const reqs = new Map();
  let inflight = 0, lastEvent = performance.now(), failed = 0;
  const onReq = (r) => { if (isData(r.url())) { inflight++; lastEvent = performance.now(); reqs.set(r, { start: lastEvent, body: r.postData()?.slice(0, 220) }); } };
  const onDone = (r) => { const e = reqs.get(r); if (e) { inflight--; lastEvent = performance.now(); e.end = lastEvent; } };
  const onFail = (r) => { const e = reqs.get(r); if (e) { inflight--; failed++; lastEvent = performance.now(); e.end = lastEvent; } };
  page.on('request', onReq); page.on('requestfinished', onDone); page.on('requestfailed', onFail);
  const t0 = performance.now();
  await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 120000 });
  const limit = 90000;
  while (performance.now() - t0 < limit) {
    await page.waitForTimeout(250);
    if (reqs.size > 0 && inflight === 0 && performance.now() - lastEvent > 4000) break;
  }
  for (const b of ['Dismiss', 'Got it', 'Skip']) await page.getByRole('button', { name: b }).first().click({ timeout: 300 }).catch(() => {});
  await page.screenshot({ path: `img/step5-${ui}-${id}.png` });
  page.off('request', onReq); page.off('requestfinished', onDone); page.off('requestfailed', onFail);
  const list = [...reqs.values()];
  const first = Math.min(...list.map((x) => x.start)), last = Math.max(...list.map((x) => x.end ?? x.start));
  console.log(JSON.stringify({ id, name, ui, requests: list.length, failed, dataMs: Math.round(last - first), slowestMs: Math.round(Math.max(...list.map((x) => (x.end ?? x.start) - x.start))), totalMs: Math.round(last - t0) }));
  if (id === '1' || id === '2') for (const x of list) console.log('   ', Math.round((x.end ?? x.start) - x.start), 'ms', (x.body ?? '').replace(/\s+/g, ' ').slice(0, 170));
}
await browser.close();
