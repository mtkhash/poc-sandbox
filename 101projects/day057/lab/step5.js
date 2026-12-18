// day57 ステップ5: argon2id に移した後のログイン（POST /tokens）を測る
//   k6 run -e MODE=one -e KIND=first  -e FROM=1001 -e N=100 step5.js   1 VU、1人1回ずつ（まだ bcrypt の人の初回）
//   k6 run -e MODE=one -e KIND=second -e FROM=1001 -e N=100 step5.js   同じ人の2回目（作り直した後）
//   k6 run -e MODE=one -e KIND=missing -e N=100 step5.js               いない名前
//   k6 run -e MODE=one -e KIND=wrong -e FROM=1001 -e N=100 step5.js    違うパスワード（argon2id の人）
//   k6 run -e MODE=all -e VUS=8 step5.js                               load0001〜load2000 を1回ずつ（作り直す）
//   k6 run -e MODE=open -e RATE=100 step5.js                           開いたモデル（最初の 3 秒は捨て、17 秒を数える）
// api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const MODE = __ENV.MODE || "one";
const KIND = __ENV.KIND || "first";
const FROM = Number(__ENV.FROM || 1001);
const N = Number(__ENV.N || 100);
const RATE = Number(__ENV.RATE || 100);
const MAXVUS = Number(__ENV.MAXVUS || 400);
const PW = "load-password-day57-xyz";
const name = (i) => `load${String(i).padStart(4, "0")}`;

const open = (rate, phase, start, dur) => ({ executor: "constant-arrival-rate", rate, timeUnit: "1s", preAllocatedVUs: 100, maxVUs: MAXVUS,
  startTime: start, duration: dur, tags: { phase } });
const scenarios =
  MODE === "one" ? { measure: { executor: "per-vu-iterations", vus: 1, iterations: N, maxDuration: "10m", tags: { phase: "measure" } } }
  : MODE === "all" ? { measure: { executor: "shared-iterations", vus: Number(__ENV.VUS || 8), iterations: 2000, maxDuration: "10m", tags: { phase: "measure" } } }
  : { warm: open(RATE, "warmup", "0s", "3s"), measure: open(RATE, "measure", "3s", __ENV.DURATION || "17s") };

export const options = {
  scenarios,
  summaryTrendStats: ["count", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{phase:measure}": [],
    "http_reqs{phase:measure}": [],
    "http_req_failed{phase:measure}": [],
    "http_reqs{phase:measure,status:200}": [],
    "http_reqs{phase:measure,status:401}": [],
    "dropped_iterations{scenario:measure}": [],
  },
};

export default function () {
  const i = exec.scenario.iterationInTest;
  let body;
  if (MODE === "one") {
    if (KIND === "missing") body = { name: `nobody${String(i).padStart(5, "0")}`, password: PW };
    else body = { name: name(FROM + i), password: KIND === "wrong" ? PW + "-wrong" : PW };
  } else {
    body = { name: name((i % 2000) + 1), password: PW };
  }
  const r = http.post(`${GO}/tokens`, JSON.stringify(body), { headers: { "Content-Type": "application/json" } });
  const want = MODE === "one" && (KIND === "missing" || KIND === "wrong") ? 401 : 200;
  check(r, { status: (x) => x.status === want });
}

export function handleSummary(d) {
  const m = (k) => d.metrics[k] && d.metrics[k].values;
  const out = {
    mode: MODE, kind: KIND, rate: RATE,
    dur: m("http_req_duration{phase:measure}"),
    reqs: m("http_reqs{phase:measure}"),
    ok200: m("http_reqs{phase:measure,status:200}"),
    s401: m("http_reqs{phase:measure,status:401}"),
    failed: m("http_req_failed{phase:measure}"),
    dropped: m("dropped_iterations{scenario:measure}"),
    checks: m("checks"),
    elapsed_ms: d.state.testRunDurationMs,
  };
  return { stdout: JSON.stringify(out) + "\n" };
}
