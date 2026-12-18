// day90 ステップ1: 画面（edge 経由の GET /、SSR）を、開いたモデル（毎秒の件数）と閉じたモデル（VU の数）で測る。
// 最初の 3 秒（warmup）は捨て、measure の 17 秒を数える。VU ごとに COOKIES（1行に1人分）を順に使う
//   k6 run -q -e MODE=open -e RATE=35 -e COOKIES=/path/cookies.txt step1.js
import http from "k6/http";
import { check } from "k6";
import exec from "k6/execution";

const WEB = __ENV.WEB || "http://localhost:8100";
const MODE = __ENV.MODE || "open";
const RATE = Number(__ENV.RATE || 35);
const VUS = Number(__ENV.VUS || 1);
const cookies = open(__ENV.COOKIES).trim().split("\n");

function stage(name, start, dur) {
  const base = { startTime: start, duration: dur, tags: { phase: name } };
  return MODE === "closed"
    ? { executor: "constant-vus", vus: VUS, ...base }
    : { executor: "constant-arrival-rate", rate: RATE, timeUnit: "1s", preAllocatedVUs: 300, maxVUs: 300, ...base };
}

export const options = {
  scenarios: { warmup: stage("warmup", "0s", "3s"), measure: stage("measure", "3s", "17s") },
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{phase:measure}": [],
    "http_reqs{phase:measure}": [],
    "checks{phase:measure}": [],
    "dropped_iterations{scenario:measure}": [],
  },
};

export default function () {
  const r = http.get(`${WEB}/`, { headers: { Cookie: cookies[(exec.vu.idInTest - 1) % cookies.length] }, redirects: 0 });
  // ログインの画面や、200 で返るエラーの画面を成功に数えない（投稿の本文があるか）
  check(r, { ok: (x) => x.status === 200 && x.body.includes("の投稿") });
}

export function handleSummary(d) {
  const m = (k) => (d.metrics[k] && d.metrics[k].values) || {};
  const t = m("http_req_duration{phase:measure}");
  return { stdout: JSON.stringify({ mode: MODE, n: MODE === "closed" ? VUS : RATE, rps: +(m("http_reqs{phase:measure}").count / 17).toFixed(1),
    p50: +t.med.toFixed(1), p95: +t["p(95)"].toFixed(1), p99: +t["p(99)"].toFixed(1), max: +t.max.toFixed(1),
    ng: m("checks{phase:measure}").fails, dropped: m("dropped_iterations{scenario:measure}").count || 0 }) + "\n" };
}
