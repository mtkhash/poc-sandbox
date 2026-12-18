// day59 ステップ4: マイグレーションの間、Go 側（lb）に負荷をかける。
//   失敗は1件ずつ（本文の先頭も）、ALL=1 なら全部の要求の開始時刻と時間を console に出す（1 秒ごとの p50・p99 のため）
//   k6 run -e GO=http://127.0.0.1:8103 [-e RATE_POST=0] [-e ALL=1] --console-output=req.log step4.js
import http from "k6/http";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8103";
const DUR = __ENV.DURATION || "40s";
const ALL = __ENV.ALL === "1";
const s = (fn, rate) => ({ executor: "constant-arrival-rate", exec: fn, rate, timeUnit: "1s", duration: DUR,
  preAllocatedVUs: Number(__ENV.PRE_VUS || 100), maxVUs: 3000 });
const scenarios = { get: s("get", Number(__ENV.RATE_GET || 180)) };
if (Number(__ENV.RATE_POST ?? 20) > 0) scenarios.post = s("post", Number(__ENV.RATE_POST ?? 20));

export const options = {
  setupTimeout: "60s",
  scenarios,
  summaryTrendStats: ["count", "med", "p(99)", "max"],
};

export function setup() {
  const tokens = [];
  for (let i = 1; i <= 20; i++) {
    const r = http.post(`${GO}/tokens`, JSON.stringify({ name: `load${String(i).padStart(4, "0")}`, password: "load-password-day57-xyz" }),
      { headers: { "Content-Type": "application/json" } });
    if (r.status !== 200) throw new Error(`login ${i}: ${r.status}`);
    tokens.push(r.json("accessToken"));
  }
  return { tokens, t0: Date.now() };
}

const tok = (d) => d.tokens[exec.vu.idInTest % d.tokens.length];
function rec(kind, start, r, ok) {
  if (r.status === ok && !ALL) return;
  const o = { start, kind, status: r.status, ms: Math.round(r.timings.duration) };
  if (r.status !== ok) { o.code = r.error_code; o.err = r.error || String(r.body || "").slice(0, 160); }
  console.log(JSON.stringify(o));
}

export function get(d) {
  const start = Date.now();
  rec("get", start, http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${tok(d)}` }, timeout: "60s" }), 200);
}
export function post(d) {
  const start = Date.now();
  rec("post", start, http.post(`${GO}/posts`, JSON.stringify({ body: `day59 s4 ${exec.scenario.iterationInTest}` }),
    { headers: { Authorization: `Bearer ${tok(d)}`, "Content-Type": "application/json" }, timeout: "60s" }), 201);
}
