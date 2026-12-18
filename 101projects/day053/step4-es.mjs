// ステップ4: 項目名を 2,000 種類に増やす。OTel のログ用の設定と、素の索引で比べる
import { rng } from './gen.mjs';
const ES = 'http://127.0.0.1:9253';
const N = 20000, KEYS = 2000, BATCH = 1000;
const post = async (p, body, type = 'application/json') => (await fetch(`${ES}/${p}`, { method: 'POST', headers: { 'content-type': type }, body: typeof body === 'string' ? body : JSON.stringify(body) })).json();

async function load(index) {
  await fetch(`${ES}/_data_stream/${index}`, { method: 'DELETE' });
  await fetch(`${ES}/${index}`, { method: 'DELETE' });
  const r = rng(7);
  const logs = index.startsWith('logs-');
  const op = logs ? 'create' : 'index';
  let errors = 0, first = null;
  for (let i = 0; i < N; i += BATCH) {
    let body = '';
    for (let k = 0; k < BATCH; k++) {
      const attrs = {};
      for (let a = 0; a < 5; a++) attrs[`attr_${Math.floor(r() * KEYS)}`] = `v${Math.floor(r() * 100)}`;
      body += `{"${op}":{}}\n${JSON.stringify({ '@timestamp': new Date(Date.now() - k * 10).toISOString(), body: { text: 'card test' }, attributes: attrs })}\n`;
    }
    const j = await post(`${index}/_bulk`, body, 'application/x-ndjson');
    for (const it of j.items) { const e = it[op].error; if (e) { errors++; first ??= `${e.type}: ${e.reason}`; } }
  }
  await post(`${index}/_refresh`, {});
  await new Promise((r) => setTimeout(r, 2000)); // 直後は件数が足りないことがあった
  await post(`${index}/_refresh`, {});
  const count = (await post(`${index}/_count`, {})).count;
  const m = await (await fetch(`${ES}/${index}/_mapping`)).json();
  const props = Object.values(m)[0].mappings.properties;
  const attrs = props.attributes?.properties ?? {};
  const mapped = Object.keys(attrs).filter((k) => k.startsWith('attr_'));
  const limit = Object.values(await (await fetch(`${ES}/${index}/_settings?include_defaults=true&flat_settings=true`)).json())[0];
  const get = (k) => limit.settings[k] ?? limit.defaults[k];
  // 項目に定義のあるキー・ないキーを1つずつ探す。_source には両方ある
  const onKey = mapped[0];
  const offNum = [...Array(KEYS).keys()].find((n) => !mapped.includes(`attr_${n}`));
  const hits = async (q) => (await post(`${index}/_search`, { size: 1, track_total_hits: true, query: q })).hits.total.value;
  const offKey = offNum === undefined ? null : `attr_${offNum}`;
  const res = { index, sent: N, errors, first, count, mapped: mapped.length, limit: get('index.mapping.total_fields.limit'), ignoreDyn: get('index.mapping.total_fields.ignore_dynamic_beyond_limit') };
  if (offKey) {
    res.offKey = offKey;
    res.existsOff = await hits({ exists: { field: `attributes.${offKey}` } });
    res.existsOn = await hits({ exists: { field: `attributes.${onKey}` } });
    // _source の中には本当にあるか、_ignored に記録があるか
    const sample = await post(`${index}/_search`, { size: 200, _source: true, query: { match_all: {} } });
    res.offInSourceOf200 = sample.hits.hits.filter((h) => h._source.attributes?.[offKey] !== undefined || h._source[`attributes.${offKey}`] !== undefined).length;
    res.ignoredDocs = await hits({ exists: { field: '_ignored' } });
  }
  return res;
}

console.log(await load('logs-card.otel-default'));
console.log(await load('plain-card'));
