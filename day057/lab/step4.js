// day57 ステップ4: ログイン（POST /tokens、bcrypt）を開いたモデルで流し、同時にタイムライン（GET /timeline）も流して、巻き込まれを測る。
// 最初の 3 秒（warmup）は捨て、measure の 17 秒を数える。タイムラインとログインは tag kind で分けて集計する
//   k6 run -e LOGIN_RATE=50 -e TL_RATE=0 step4.js      ログインだけ
//   k6 run -e LOGIN_RATE=50 -e TL_RATE=1000 step4.js   混ぜる
// api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const LOGIN_RATE = Number(__ENV.LOGIN_RATE || 0);
const TL_RATE = Number(__ENV.TL_RATE || 0);
const MAXVUS = Number(__ENV.MAXVUS || 400);
const PW = "load-password-day57-xyz";
const name = (i) => `load${String((i % 2000) + 1).padStart(4, "0")}`;

function stage(fn, rate, phase, start, dur) {
  return { executor: "constant-arrival-rate", exec: fn, rate, timeUnit: "1s", preAllocatedVUs: Math.min(MAXVUS, 100), maxVUs: MAXVUS,
    startTime: start, duration: dur, tags: { phase } };
}
const scenarios = {};
if (TL_RATE > 0) {
  scenarios.tl_warm = stage("timeline", TL_RATE, "warmup", "0s", "3s");
  scenarios.tl_measure = stage("timeline", TL_RATE, "measure", "3s", "17s");
}
if (LOGIN_RATE > 0) {
  scenarios.login_warm = stage("login", LOGIN_RATE, "warmup", "0s", "3s");
  scenarios.login_measure = stage("login", LOGIN_RATE, "measure", "3s", "17s");
}

export const options = {
  setupTimeout: "120s",
  scenarios,
  summaryTrendStats: ["count", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{kind:tl,phase:measure}": [],
    "http_req_duration{kind:login,phase:measure}": [],
    "http_reqs{kind:tl,phase:measure}": [],
    "http_reqs{kind:login,phase:measure}": [],
    "http_req_failed{kind:tl,phase:measure}": [],
    "http_req_failed{kind:login,phase:measure}": [],
    "http_reqs{kind:login,phase:measure,status:200}": [],
    "http_reqs{kind:login,phase:measure,status:429}": [],
    "dropped_iterations{scenario:tl_measure}": [],
    "dropped_iterations{scenario:login_measure}": [],
  },
};

export function setup() {
  if (TL_RATE === 0) return { tokens: [] };
  const reqs = [];
  for (let i = 0; i < 200; i++) {
    reqs.push(["POST", `${GO}/tokens`, JSON.stringify({ name: name(i), password: PW }), { headers: { "Content-Type": "application/json" }, tags: { phase: "setup" } }]);
  }
  const tokens = [];
  for (let i = 0; i < reqs.length; i += 20) {
    for (const r of http.batch(reqs.slice(i, i + 20))) {
      if (r.status !== 200) throw new Error(`login: ${r.status}`);
      tokens.push(r.json("accessToken"));
    }
  }
  return { tokens };
}

export function timeline(data) {
  const t = data.tokens[(exec.vu.idInTest - 1) % data.tokens.length];
  const r = http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${t}` }, tags: { kind: "tl" } });
  check(r, { "200": (x) => x.status === 200 });
}

export function login() {
  const r = http.post(`${GO}/tokens`, JSON.stringify({ name: name(exec.scenario.iterationInTest), password: PW }),
    { headers: { "Content-Type": "application/json" }, tags: { kind: "login" } });
  check(r, { "200": (x) => x.status === 200 });
}

export function handleSummary(d) {
  const m = (k) => (d.metrics[k] && d.metrics[k].values) || {};
  const one = (kind, sc) => {
    const dur = m(`http_req_duration{kind:${kind},phase:measure}`);
    const n = m(`http_reqs{kind:${kind},phase:measure}`).count || 0;
    return { count: n, rps: n / 17, p50: dur.med, p95: dur["p(95)"], p99: dur["p(99)"], max: dur.max,
      failed: m(`http_req_failed{kind:${kind},phase:measure}`).passes || 0, dropped: m(`dropped_iterations{scenario:${sc}}`).count || 0 };
  };
  const row = { loginRate: LOGIN_RATE, tlRate: TL_RATE };
  if (TL_RATE > 0) row.tl = one("tl", "tl_measure");
  if (LOGIN_RATE > 0) row.login = { ...one("login", "login_measure"),
    s200: m("http_reqs{kind:login,phase:measure,status:200}").count || 0, s429: m("http_reqs{kind:login,phase:measure,status:429}").count || 0 };
  return { stdout: JSON.stringify(row) + "\n" };
}
