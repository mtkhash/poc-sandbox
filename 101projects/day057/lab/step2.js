// day57 ステップ2: Go に直の GET /timeline を、閉じたモデル（VU の数）と開いたモデル（毎秒の件数）で段ごとに測る。
// 段ごとに k6 を別に流す。最初の 3 秒（warmup）は捨て、measure の 17 秒を数える。VU ごとに別の利用者（load0001〜）のトークン
//   k6 run -e MODE=closed -e VUS=50 step2.js
//   k6 run -e MODE=open -e RATE=2000 step2.js
// ログインを何人分もするので、api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const MODE = __ENV.MODE || "closed";
const VUS = Number(__ENV.VUS || 10);
const RATE = Number(__ENV.RATE || 1000);
const MAXVUS = Number(__ENV.MAXVUS || 400);
const USERS = MODE === "closed" ? VUS : Math.min(200, MAXVUS);

function stage(name, start, dur) {
  const base = { startTime: start, duration: dur, tags: { phase: name } };
  return MODE === "closed"
    ? { executor: "constant-vus", vus: VUS, ...base }
    : { executor: "constant-arrival-rate", rate: RATE, timeUnit: "1s", preAllocatedVUs: MAXVUS, maxVUs: MAXVUS, ...base };
}

export const options = {
  setupTimeout: "120s",
  scenarios: { warmup: stage("warmup", "0s", "3s"), measure: stage("measure", "3s", "17s") },
  summaryTrendStats: ["count", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{phase:measure}": [],
    "http_reqs{phase:measure}": [],
    "http_req_failed{phase:measure}": [],
    "dropped_iterations{scenario:measure}": [],
  },
};

export function setup() {
  const reqs = [];
  for (let i = 1; i <= USERS; i++) {
    const name = `load${String(i).padStart(4, "0")}`;
    reqs.push(["POST", `${GO}/tokens`, JSON.stringify({ name, password: "load-password-day57-xyz" }), { headers: { "Content-Type": "application/json" }, tags: { phase: "setup" } }]);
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

export default function (data) {
  const t = data.tokens[(exec.vu.idInTest - 1) % data.tokens.length];
  const r = http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${t}` } });
  check(r, { "200": (x) => x.status === 200 });
}

export function handleSummary(d) {
  const m = (k) => d.metrics[k] && d.metrics[k].values;
  const dur = m("http_req_duration{phase:measure}") || {};
  const reqs = m("http_reqs{phase:measure}") || {};
  const fail = m("http_req_failed{phase:measure}") || {};
  const drop = m("dropped_iterations{scenario:measure}") || {};
  const row = { mode: MODE, vus: VUS, rate: RATE, count: reqs.count, rps: (reqs.count || 0) / 17,
    p50: dur.med, p90: dur["p(90)"], p95: dur["p(95)"], p99: dur["p(99)"], max: dur.max,
    failRate: fail.rate, failed: fail.passes, dropped: drop.count || 0 };
  return { stdout: JSON.stringify(row) + "\n" };
}
