// ステップ6: ES の保持。短い ILM で消える時間と、1 行の削除で何が起きるかを測る
const ES = 'http://127.0.0.1:9253';
const j = async (m, p, b) => { const r = await fetch(`${ES}/${p}`, { method: m, headers: { 'content-type': 'application/json' }, body: b === undefined ? undefined : typeof b === 'string' ? b : JSON.stringify(b) }); return r.json(); };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const policy = await j('GET', '_ilm/policy/logs');
console.log('既定の logs ポリシー', JSON.stringify(policy.logs?.policy?.phases));

// ILM: 30 秒で rollover、rollover の 1 分後に消す
await j('PUT', '_cluster/settings', { transient: { 'indices.lifecycle.poll_interval': '5s' } });
await j('PUT', '_ilm/policy/ret53', { policy: { phases: { hot: { actions: { rollover: { max_age: '30s', min_docs: 1 } } }, delete: { min_age: '1m', actions: { delete: {} } } } } });
await j('PUT', '_index_template/ret53', { index_patterns: ['ret53'], data_stream: {}, priority: 500, template: { settings: { 'index.lifecycle.name': 'ret53', 'index.number_of_replicas': 0 } } });
await j('DELETE', '_data_stream/ret53');
const t0 = Date.now();
let body = '';
for (let i = 0; i < 20000; i++) body += `{"create":{}}\n{"@timestamp":"${new Date().toISOString()}","msg":"line ${i}"}\n`;
await fetch(`${ES}/ret53/_bulk`, { method: 'POST', headers: { 'content-type': 'application/x-ndjson' }, body });
const seen = new Set();
let gone = null;
for (let i = 0; i < 80; i++) {
  await sleep(5000);
  const idx = await j('GET', '_cat/indices/.ds-ret53-*?format=json&h=index,docs.count&expand_wildcards=all');
  const line = idx.map((x) => `${x.index.split('-').pop()}:${x['docs.count']}`).join(' ');
  if (!seen.has(line)) { seen.add(line); console.log(`${Math.round((Date.now() - t0) / 1000)}s`, line); }
  await j('POST', 'ret53/_refresh', {});
  const c = (await j('GET', 'ret53/_count')).count;
  if (c === 0) { gone = (Date.now() - t0) / 1000; break; }
}
console.log('全部消えるまで', gone, '秒');
await j('DELETE', '_data_stream/ret53'); await j('DELETE', '_index_template/ret53'); await j('DELETE', '_ilm/policy/ret53');
await j('PUT', '_cluster/settings', { transient: { 'indices.lifecycle.poll_interval': null } });

// 1 行の削除
const DS = 'logs-generic.otel-default';
const user = 'u006387';
const shard = async () => (await j('GET', `_cat/shards/${DS}?format=json&h=prirep,docs,store,segments.count&bytes=kb`)).find((x) => x.prirep === 'p');
const stat = async () => { const s = await j('GET', `${DS}/_stats/docs,store`); return { docs: s._all.primaries.docs.count, deleted: s._all.primaries.docs.deleted, kb: Math.round(s._all.primaries.store.size_in_bytes / 1024) }; };
const hits = async () => (await j('POST', `${DS}/_search?track_total_hits=true&size=0`, { query: { term: { 'attributes.user_id': user } } })).hits.total.value;
console.log('削除の前', await hits(), await stat());
let t = Date.now();
const d = await j('POST', `${DS}/_delete_by_query?refresh=true&conflicts=proceed`, { query: { term: { 'attributes.user_id': user } } });
console.log('delete_by_query', Date.now() - t, 'ms', { deleted: d.deleted, failures: d.failures?.length, error: d.error?.reason });
console.log('削除の後', await hits(), await stat());
t = Date.now();
await j('POST', `${DS}/_forcemerge?only_expunge_deletes=true`, {});
console.log('forcemerge', Date.now() - t, 'ms', await stat());
