// 台を止めた時の失敗を数える（day34 ステップ5 の写し。day64 ステップ3 で、失敗が返るまでの時間を足した）。一定の間隔でリクエストを送り続け、結果を秒ごとにまとめる。
// 使い方: node failover.mjs --url http://127.0.0.1:8104 [--kind get|post] [--rps 40] [--secs 25] [--client-timeout 5000]
// get = GET /v2/openapi.yaml（200 が正しい）、post = POST /tokens（間違いのパスワードで 401 が正しい。IP は毎回替えて回数の制限に当たらないようにする）
import { parseArgs } from "node:util";
const { values: a } = parseArgs({ options: { url: { type: "string" }, kind: { type: "string", default: "get" }, rps: { type: "string", default: "40" }, secs: { type: "string", default: "25" }, "client-timeout": { type: "string", default: "5000" } } });
const t0 = Date.now(), end = t0 + Number(a.secs) * 1000, rows = [];
let n = 0;
async function one() {
  const i = n++, start = Date.now();
  let outcome;
  try {
    const r = a.kind === "post"
      ? await fetch(`${a.url}/tokens`, { method: "POST", headers: { "content-type": "application/json", "x-proxy-secret": "local-only-proxy-secret-sns", "x-client-ip": `198.51.100.${i % 250}` }, body: JSON.stringify({ name: `f${i}`, password: "wrong-password-123" }), signal: AbortSignal.timeout(Number(a["client-timeout"])) })
      : await fetch(`${a.url}/v2/openapi.yaml`, { signal: AbortSignal.timeout(Number(a["client-timeout"])) });
    await r.arrayBuffer();
    outcome = String(r.status);
  } catch (e) { outcome = e.name === "TimeoutError" ? "client-timeout" : "error"; }
  rows.push({ sec: Math.floor((start - t0) / 1000), ms: Date.now() - start, outcome });
}
const good = a.kind === "post" ? "401" : "200";
await new Promise((res) => { const h = setInterval(() => { if (Date.now() >= end) { clearInterval(h); res(); } else one(); }, 1000 / Number(a.rps)); });
await new Promise((r) => setTimeout(r, Number(a["client-timeout"]) + 500)); // 待っているリクエストの分
const bad = rows.filter((r) => r.outcome !== good);
const perSec = {};
for (const r of rows) { const s = (perSec[r.sec] ??= { n: 0, bad: 0 }); s.n++; if (r.outcome !== good) s.bad++; }
const byOutcome = {};
for (const r of bad) byOutcome[r.outcome] = (byOutcome[r.outcome] ?? 0) + 1;
const bms = bad.map((r) => r.ms).sort((x, y) => x - y);
const q = (v, p) => v.length ? v[Math.min(v.length - 1, Math.floor(v.length * p))] : null;
const ms = rows.map((r) => r.ms).sort((x, y) => x - y);
console.log(JSON.stringify({ sent: rows.length, failed: bad.length, byOutcome, firstBadSec: bad.length ? Math.min(...bad.map((r) => r.sec)) : null, lastBadSec: bad.length ? Math.max(...bad.map((r) => r.sec)) : null, p50ms: ms[Math.floor(ms.length / 2)], p99ms: ms[Math.floor(ms.length * 0.99)], maxms: ms.at(-1), badMs: { min: bms[0] ?? null, p50: q(bms, 0.5), p90: q(bms, 0.9), max: bms.at(-1) ?? null }, failedPerSec: Object.fromEntries(Object.entries(perSec).filter(([, v]) => v.bad).map(([k, v]) => [k, v.bad])) }));
