// day57 ステップ6: 同時のハッシュを絞った時のログイン（POST /tokens）。200 と 503 の時間を分けて数える。
// 最初の 3 秒（warmup）は捨て、measure の 17 秒を数える
//   k6 run -e MODE=open -e RATE=200 step6.js                 ログインだけ
//   k6 run -e MODE=mixed -e RATE=200 -e TL_RATE=1000 step6.js  タイムライン（GET /timeline）も流す
// api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
import http from "k6/http";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const MODE = __ENV.MODE || "open";
const RATE = Number(__ENV.RATE || 200);
const TL_RATE = MODE === "mixed" ? Number(__ENV.TL_RATE || 1000) : 0;
const MAXVUS = Number(__ENV.MAXVUS || 400);
const PW = "load-password-day57-xyz";
const name = (i) => `load${String((i % 2000) + 1).padStart(4, "0")}`;

const stage = (fn, rate, phase, start, dur) => ({ executor: "constant-arrival-rate", exec: fn, rate, timeUnit: "1s",
  preAllocatedVUs: Math.min(MAXVUS, 100), maxVUs: MAXVUS, startTime: start, duration: dur, tags: { phase } });
const scenarios = {
  login_warm: stage("login", RATE, "warmup", "0s", "3s"),
  login_measure: stage("login", RATE, "measure", "3s", "17s"),
};
if (TL_RATE > 0) {
  scenarios.tl_warm = stage("timeline", TL_RATE, "warmup", "0s", "3s");
  scenarios.tl_measure = stage("timeline", TL_RATE, "measure", "3s", "17s");
}

export const options = {
  setupTimeout: "180s",
  scenarios,
  summaryTrendStats: ["count", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{kind:login,phase:measure,status:200}": [],
    "http_req_duration{kind:login,phase:measure,status:503}": [],
    "http_req_duration{kind:tl,phase:measure}": [],
    "http_reqs{kind:login,phase:measure}": [],
    "http_reqs{kind:login,phase:measure,status:200}": [],
    "http_reqs{kind:login,phase:measure,status:503}": [],
    "http_reqs{kind:login,phase:measure,status:0}": [],
    "http_reqs{kind:tl,phase:measure}": [],
    "http_req_failed{kind:tl,phase:measure}": [],
    "dropped_iterations{scenario:login_measure}": [],
    "dropped_iterations{scenario:tl_measure}": [],
  },
};

export function setup() {
  if (TL_RATE === 0) return { tokens: [] };
  const tokens = [];
  for (let i = 0; tokens.length < 200 && i < 2000; i++) { // 1人ずつ（絞った時に 503 で落ちないように）
    const r = http.post(`${GO}/tokens`, JSON.stringify({ name: name(i), password: PW }), { headers: { "Content-Type": "application/json" }, tags: { phase: "setup" } });
    if (r.status === 200) tokens.push(r.json("accessToken"));
  }
  return { tokens };
}

export function login() {
  http.post(`${GO}/tokens`, JSON.stringify({ name: name(exec.scenario.iterationInTest), password: PW }),
    { headers: { "Content-Type": "application/json" }, tags: { kind: "login" } });
}

export function timeline(data) {
  const t = data.tokens[(exec.vu.idInTest - 1) % data.tokens.length];
  http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${t}` }, tags: { kind: "tl" } });
}

export function handleSummary(d) {
  const m = (k) => (d.metrics[k] && d.metrics[k].values) || {};
  const pick = (v) => ({ count: v.count, p50: v.med, p95: v["p(95)"], p99: v["p(99)"], max: v.max });
  const all = m("http_reqs{kind:login,phase:measure}").count || 0;
  const ok = m("http_reqs{kind:login,phase:measure,status:200}").count || 0;
  const row = {
    mode: MODE, rate: RATE, tlRate: TL_RATE,
    login: { all, s200: ok, s503: m("http_reqs{kind:login,phase:measure,status:503}").count || 0,
      s0: m("http_reqs{kind:login,phase:measure,status:0}").count || 0, okRate: all ? ok / all : 0, okRps: ok / 17,
      ok: pick(m("http_req_duration{kind:login,phase:measure,status:200}")),
      busy: pick(m("http_req_duration{kind:login,phase:measure,status:503}")),
      dropped: m("dropped_iterations{scenario:login_measure}").count || 0 },
  };
  if (TL_RATE > 0) {
    const n = m("http_reqs{kind:tl,phase:measure}").count || 0;
    row.tl = { count: n, rps: n / 17, ...pick(m("http_req_duration{kind:tl,phase:measure}")),
      failed: m("http_req_failed{kind:tl,phase:measure}").passes || 0, dropped: m("dropped_iterations{scenario:tl_measure}").count || 0 };
  }
  return { stdout: JSON.stringify(row) + "\n" };
}
