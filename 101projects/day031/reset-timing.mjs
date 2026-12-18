// リセットの依頼の時間で、登録の有無が分かるか（day31 ステップ4）。
// いるメール（t0..@example.test）と、いないメール（n0..@example.test）を交互に POST /password-resets に送り、時間の中央値を比べる。
// 依頼の回数の制限（メールごと・IP ごと）に当たらないよう、メールは毎回替え、IP は合言葉付きの X-Client-IP で替える（手元の実験だけ）
// 使い方: node reset-timing.mjs --setup（いる人を作る）/ node reset-timing.mjs [--round 1]
import { parseArgs } from "node:util";

const { values: a } = parseArgs({ options: { setup: { type: "boolean" }, n: { type: "string", default: "20" }, round: { type: "string", default: "1" } } });
const GO = "http://127.0.0.1:8101";
const N = Number(a.n);

if (a.setup) {
  for (let i = 0; i < N; i++) {
    const r = await fetch(`${GO}/users`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name: `t${i}`, password: `timing user ${i} river lamp ${Math.random()}`, displayName: `t${i}`, email: `t${i}@example.test` }),
    });
    if (r.status !== 201) console.log(i, r.status, await r.text());
  }
  process.exit(0);
}

async function once(email, ip) {
  const t = performance.now();
  const r = await fetch(`${GO}/password-resets`, {
    method: "POST",
    headers: { "content-type": "application/json", "x-proxy-secret": "local-only-proxy-secret-sns", "x-client-ip": ip },
    body: JSON.stringify({ email }),
  });
  await r.arrayBuffer();
  return { status: r.status, ms: performance.now() - t };
}

const median = (xs) => xs.sort((x, y) => x - y)[Math.floor(xs.length / 2)];
const found = [], missing = [], statuses = new Set();
for (let i = 0; i < N; i++) {
  const x = await once(`t${i}@example.test`, `203.0.113.${i}`);
  const y = await once(`n${a.round}-${i}@example.test`, `203.0.113.${100 + i}`);
  found.push(x.ms);
  missing.push(y.ms);
  statuses.add(x.status).add(y.status);
}
console.log(JSON.stringify({ statuses: [...statuses], foundMedianMs: +median(found).toFixed(1), missingMedianMs: +median(missing).toFixed(1) }));
