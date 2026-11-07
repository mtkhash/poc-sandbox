// ステップ2: 同じ 100 万行を1か所へ流し、速さ・断られた回数・メモリの最大を測る
// node step2.mjs es|loki [行数]  /  node step2.mjs dump <file> [行数]
import { spawn } from 'node:child_process';
import { createWriteStream } from 'node:fs';
import { rng, makeLine, toOtlp } from './gen.mjs';

const target = process.argv[2];
const dumpFile = target === 'dump' ? process.argv[3] : null;
const N = Number(process.argv[target === 'dump' ? 4 : 3] ?? 1_000_000);
const PORT = { es: 4354, loki: 4355 }[target];
const SEED = 1;
const BATCH = 1000;
const CONC = 4;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const r = rng(SEED);
const stepMs = 3_000_000 / N; // 50 分に散らす
// AGE_H: ステップ6 で保持を超えた古い行を作る
const start = Math.floor(Date.now() / 60000) * 60000 - 3_000_000 - Number(process.env.AGE_H ?? 0) * 3_600_000;

if (dumpFile) {
  const w = createWriteStream(dumpFile);
  for (let i = 0; i < N; i++) { const { ts, ...l } = makeLine(r, i, start, stepMs); w.write(`${JSON.stringify({ time: new Date(ts).toISOString(), ...l })}\n`); }
  w.end();
  await new Promise((res) => w.on('close', res));
  process.exit(0);
}

let peak = {};
const stats = spawn('sh', ['-c', 'while true; do docker stats --no-stream --format "{{.Name}} {{.MemUsage}}"; done'], { detached: true });
stats.stdout.on('data', (d) => {
  for (const line of String(d).split('\n')) {
    const m = line.match(/^day053-(\S+)-1 ([\d.]+)(MiB|GiB)/);
    if (m) peak[m[1]] = Math.max(peak[m[1]] ?? 0, Number(m[2]) * (m[3] === 'GiB' ? 1024 : 1));
  }
});

let sent = 0, rejected = 0, next = 0;
const statuses = {};
async function worker() {
  while (next < N) {
    const lines = [];
    const from = next;
    const to = Math.min(N, from + BATCH);
    next = to;
    for (let i = from; i < to; i++) lines.push(makeLine(r, i, start, stepMs));
    const body = JSON.stringify(toOtlp(lines));
    for (;;) {
      const res = await fetch(`http://127.0.0.1:${PORT}/v1/logs`, { method: 'POST', headers: { 'content-type': 'application/json' }, body });
      statuses[res.status] = (statuses[res.status] ?? 0) + 1;
      await res.arrayBuffer();
      if (res.ok) break;
      rejected++;
      await sleep(200);
    }
    sent += lines.length;
  }
}

const t0 = Date.now();
await Promise.all(Array.from({ length: CONC }, worker));
const sendMs = Date.now() - t0;

async function esCount() {
  const ds = `logs-${process.env.DATASET ?? 'generic'}.otel-default`;
  await fetch(`http://127.0.0.1:9253/${ds}/_refresh`, { method: 'POST' });
  const j = await (await fetch(`http://127.0.0.1:9253/${ds}/_count`)).json();
  return j.count ?? 0;
}
// lines_received は再送も数えるので、完了は検索で数えた保存数で見る
async function lokiCounts() {
  const metrics = await fetch('http://127.0.0.1:3153/metrics').then((x) => x.text()).catch(() => '');
  const sum = (re) => metrics.split('\n').filter((l) => re.test(l)).reduce((n, l) => n + Number(l.split(' ').pop()), 0);
  const q = new URLSearchParams({ query: 'sum(count_over_time({service_name=~".+"}[3h]))', time: String(Date.now() * 1e6) });
  const j = await fetch(`http://127.0.0.1:3153/loki/api/v1/query?${q}`).then((x) => x.json()).catch(() => null);
  return { stored: Number(j?.data?.result?.[0]?.value?.[1] ?? 0), received: sum(/^loki_distributor_lines_received_total/), discarded: sum(/^loki_discarded_samples_total/) };
}

// 受け取った数が増えなくなるか、全部入るまで待つ
let last = -1, stale = 0, done = 0, disc = 0, recv = 0;
while (stale < 40) {
  if (target === 'es') done = await esCount();
  else { const c = await lokiCounts(); done = Math.max(done, c.stored); recv = c.received; disc = Math.max(disc, c.discarded); }
  if (done >= N) break;
  stale = done === last ? stale + 1 : 0;
  last = done;
  await sleep(500);
}
const allMs = Date.now() - t0;
process.kill(-stats.pid);
console.log(JSON.stringify({ target, N, sendMs, allMs, linesPerSec: Math.round(done / (allMs / 1000)), done, received: recv, discarded: disc, rejected, statuses, peakMiB: Object.fromEntries(Object.entries(peak).map(([k, v]) => [k, Math.round(v)])) }));
process.exit(0);
