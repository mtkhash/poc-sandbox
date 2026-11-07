// ステップ6: 古さの違う行が消えるまでを見る。1 行の削除（delete API）も測る
const L = 'http://127.0.0.1:3153';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const count = async (fromH, toH) => {
  const end = Date.now() - toH * 3600000;
  const dur = Math.round(fromH - toH);
  const q = new URLSearchParams({ query: `sum(count_over_time({service_name=~".+"}[${dur}h]))`, time: `${end}000000` });
  const j = await fetch(`${L}/loki/api/v1/query?${q}`).then((x) => x.json()).catch(() => null);
  return Number(j?.data?.result?.[0]?.value?.[1] ?? 0);
};
const snap = async () => ({ new: await count(1.5, 0), old3h: await count(5, 2), old48h: await count(50, 46) });
const t0 = Date.now();
const user = 'u006387';
let last = '';
const snapUser = async () => {
  const q = new URLSearchParams({ query: `{service_name=~".+"} | user_id="${user}"`, start: `${Date.now() - 5400000}000000`, end: `${Date.now()}000000`, limit: '500' });
  const j = await fetch(`${L}/loki/api/v1/query_range?${q}`).then((x) => x.json()).catch(() => null);
  return j?.data?.result?.reduce((n, s) => n + s.values.length, 0) ?? -1;
};
console.log('開始', await snap(), 'user 行', await snapUser());
// 1 行の削除は最初の実行で測った。NO_DELETE=1 で飛ばす
if (!process.env.NO_DELETE) {
const del = new URLSearchParams({ query: `{service_name=~".+"} | user_id="${user}"`, start: String(Math.floor((Date.now() - 5400000) / 1000)), end: String(Math.floor(Date.now() / 1000)) });
const r = await fetch(`${L}/loki/api/v1/delete?${del}`, { method: 'POST' });
console.log('delete API', r.status, (await r.text()).slice(0, 120));
}
const pending = async () => (await fetch(`${L}/loki/api/v1/delete`).then((x) => x.json()).catch(() => [])).map((d) => d.status).join(',');
for (let i = 0; i < 32; i++) {
  const s = { ...(await snap()), user: await snapUser(), req: await pending() };
  const line = JSON.stringify(s);
  if (line !== last) { console.log(`${Math.round((Date.now() - t0) / 1000)}s`, line); last = line; }
  if (s.old48h === 0 && s.old3h === 0 && (process.env.NO_DELETE || (s.user === 0 && s.req === 'processed'))) break;
  await sleep(15000);
}
