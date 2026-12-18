// day57 ステップ3: いいねの書き込みの重さ。load0001 が load0002 の投稿に PUT /posts/{id}/like → DELETE を繰り返す（1 VU）。
// 索引 likes_user（015）の前後で比べる。最初の 2 秒は捨てる
//   k6 run -q -e DURATION=10s step3-like.js
import http from "k6/http";
import { check } from "k6";

const GO = __ENV.GO || "http://127.0.0.1:8101";
export const options = {
  scenarios: {
    warmup: { executor: "constant-vus", vus: 1, duration: "2s", tags: { phase: "warmup" } },
    measure: { executor: "constant-vus", vus: 1, duration: __ENV.DURATION || "10s", startTime: "2s", tags: { phase: "measure" } },
  },
  summaryTrendStats: ["count", "med", "p(95)", "p(99)", "max"],
  thresholds: {
    "http_req_duration{phase:measure,op:put}": [],
    "http_req_duration{phase:measure,op:delete}": [],
    "http_req_failed{phase:measure}": [],
  },
};

export function setup() {
  const r = http.post(`${GO}/tokens`, JSON.stringify({ name: "load0001", password: "load-password-day57-xyz" }), { headers: { "Content-Type": "application/json" } });
  if (r.status !== 200) throw new Error(`login: ${r.status}`);
  const token = r.json("accessToken");
  const p = http.get(`${GO}/users/load0002/posts`, { headers: { Authorization: `Bearer ${token}` } });
  return { token, post: p.json("items.0.id") };
}

export default function (d) {
  const h = { headers: { Authorization: `Bearer ${d.token}` } };
  const a = http.put(`${GO}/posts/${d.post}/like`, null, { ...h, tags: { op: "put" } });
  const b = http.del(`${GO}/posts/${d.post}/like`, null, { ...h, tags: { op: "delete" } });
  check(a, { "put 204": (x) => x.status === 204 });
  check(b, { "delete 204": (x) => x.status === 204 });
}

export function handleSummary(d) {
  const m = (k) => (d.metrics[k] && d.metrics[k].values) || {};
  const row = (op) => { const v = m(`http_req_duration{phase:measure,op:${op}}`); return { op, count: v.count, p50: v.med, p95: v["p(95)"], p99: v["p(99)"], max: v.max }; };
  return { stdout: JSON.stringify({ put: row("put"), delete: row("delete"), failRate: m("http_req_failed{phase:measure}").rate }) + "\n" };
}
