// ステップ2: Collector を通さず ES の _bulk に直接入れる。どこが詰まるかの切り分け
import { rng, makeLine } from './gen.mjs';
const [index, nArg, concArg] = process.argv.slice(2);
const N = Number(nArg ?? 100000), CONC = Number(concArg ?? 4), BATCH = 1000;
const r = rng(1); const start = Date.now() - 3_000_000; const stepMs = 3_000_000 / N;
let next = 0;
const op = index.startsWith('logs-') ? 'create' : 'index';
async function worker() {
  while (next < N) {
    const from = next, to = Math.min(N, from + BATCH); next = to;
    let body = '';
    for (let i = from; i < to; i++) {
      const l = makeLine(r, i, start, stepMs);
      body += `{"${op}":{}}\n${JSON.stringify({ '@timestamp': new Date(l.ts).toISOString(), severity_text: l.level, body: { text: l.body }, trace_id: l.trace_id, span_id: l.span_id, resource: { attributes: { 'service.name': l.service } }, attributes: { 'http.method': l.method, 'http.route': l.route, 'url.path': l.path, 'http.status': l.status, user_id: l.user_id, duration_ms: l.duration_ms } })}\n`;
    }
    const res = await fetch(`http://127.0.0.1:9253/${index}/_bulk`, { method: 'POST', headers: { 'content-type': 'application/x-ndjson' }, body });
    const j = await res.json();
    if (j.errors) { console.log(JSON.stringify(j.items.find((x) => x[op]?.error)).slice(0, 400)); process.exit(1); }
  }
}
const t0 = Date.now();
await Promise.all(Array.from({ length: CONC }, worker));
const ms = Date.now() - t0;
console.log(index, N, `${ms}ms`, Math.round(N / (ms / 1000)), 'lines/s');
