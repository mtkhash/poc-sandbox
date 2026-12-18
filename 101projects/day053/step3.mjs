// ステップ3: 同じ 100 万行を5種類の探し方で引く。1回目と、2〜6回目の中央値を分ける
import { readFileSync } from 'node:fs';
const [dump] = process.argv.slice(2);
const ES = 'http://127.0.0.1:9253/logs-generic.otel-default';
const LOKI = 'http://127.0.0.1:3153/loki/api/v1';
const lines = readFileSync(dump, 'utf8').split('\n', 500002);
const sample = JSON.parse(lines[500000]);
const { trace_id, user_id } = sample;

const esPost = async (path, body) => (await fetch(`${ES}/${path}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) })).json();

// それぞれの時間の範囲を調べる（ES と Loki は入れた時刻が違う）
const r = await esPost('_search', { size: 0, aggs: { a: { min: { field: '@timestamp' } }, b: { max: { field: '@timestamp' } } } });
const esFrom = r.aggregations.a.value, esTo = r.aggregations.b.value;
const nowNs = BigInt(Date.now()) * 1000000n;
const q0 = new URLSearchParams({ query: 'sum(count_over_time({service_name=~".+"}[1m]))', start: String(nowNs - 6n * 3600n * 1000000000n), end: String(nowNs), step: '60' });
const v = (await (await fetch(`${LOKI}/query_range?${q0}`)).json()).data.result[0].values;
const lkTo = Number(v.at(-1)[0]) * 1000, lkFrom = Number(v[0][0]) * 1000 - 60000;
console.log('ES', new Date(esFrom).toISOString(), new Date(esTo).toISOString(), 'Loki', new Date(lkFrom).toISOString(), new Date(lkTo).toISOString());
console.log({ trace_id, user_id });

const ms = (x) => BigInt(Math.round(x)) * 1000000n;
const esRange = { range: { '@timestamp': { gte: esFrom, lte: esTo } } };
const logQ = (query, from, to, limit) => `${LOKI}/query_range?${new URLSearchParams({ query, start: String(ms(from)), end: String(ms(to)), limit: String(limit) })}`;
const metricQ = (query, to) => `${LOKI}/query?${new URLSearchParams({ query, time: String(ms(to)) })}`;
const count = (j) => j.data.resultType === 'streams' ? j.data.result.reduce((n, s) => n + s.values.length, 0) : j.data.result.length;

const CASES = [
  ['A service で絞って 5 分の 100 行',
    { size: 100, sort: [{ '@timestamp': 'desc' }], query: { bool: { filter: [{ term: { 'resource.attributes.service.name': 'api' } }, { range: { '@timestamp': { gte: esTo - 300000, lte: esTo } } }] } } },
    () => logQ('{service_name="api"}', lkTo - 300000, lkTo, 100)],
  ['B 本文の稀な語（10 行）',
    { size: 100, query: { match_phrase: { 'body.text': 'pool exhausted' } } },
    () => logQ('{service_name=~".+"} |= "pool exhausted"', lkFrom, lkTo, 100)],
  ['B2 B を service で絞る（mailer は 3%）',
    { size: 100, query: { bool: { must: { match_phrase: { 'body.text': 'pool exhausted' } }, filter: { term: { 'resource.attributes.service.name': 'mailer' } } } } },
    () => logQ('{service_name="mailer"} |= "pool exhausted"', lkFrom, lkTo, 100)],
  ['C trace_id で 1 行',
    { size: 10, query: { term: { trace_id } } },
    () => logQ(`{service_name=~".+"} | trace_id="${trace_id}"`, lkFrom, lkTo, 10)],
  ['D user_id で探す',
    { size: 500, query: { term: { 'attributes.user_id': user_id } } },
    () => logQ(`{service_name=~".+"} | user_id="${user_id}"`, lkFrom, lkTo, 500)],
  ['E 1 時間のステータスごとの件数',
    { size: 0, query: esRange, aggs: { s: { terms: { field: 'attributes.http.status', size: 50 } } } },
    () => metricQ('sum by (http_status) (count_over_time({service_name=~".+"}[1h]))', lkTo)],
];

const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
await fetch(`${ES}/_cache/clear`, { method: 'POST' });
const out = [];
for (const [name, esBody, lk] of CASES) {
  const es = [], took = [], loki = [];
  let esHits, lkHits, stats;
  // 交互に測ると Loki の処理の直後に ES が当たるので、続けて測ってから待って次へ行く
  for (let i = 0; i < 6; i++) {
    const t = performance.now();
    const j = await esPost('_search', { track_total_hits: true, ...esBody });
    es.push(performance.now() - t);
    if (j.error) throw new Error(JSON.stringify(j.error));
    took.push(j.took);
    esHits = esBody.aggs ? j.aggregations.s.buckets.length : j.hits.total.value;
  }
  for (let i = 0; i < 6; i++) {
    const t = performance.now();
    const res = await fetch(lk());
    const k = await res.json();
    if (!res.ok || k.status !== 'success') throw new Error(JSON.stringify(k).slice(0, 300));
    loki.push(performance.now() - t);
    lkHits = count(k);
    stats = k.data.stats?.summary;
  }
  await new Promise((res) => setTimeout(res, 2000));
  out.push({ name, es1: Math.round(es[0]), es: +med(es.slice(1)).toFixed(1), took: med(took.slice(1)), loki1: Math.round(loki[0]), loki: Math.round(med(loki.slice(1))), esHits, lkHits, lines: stats?.totalLinesProcessed, MB: Math.round((stats?.totalBytesProcessed ?? 0) / 1e6), MBs: Math.round((stats?.bytesProcessedPerSecond ?? 0) / 1e6) });
}
console.table(out);
