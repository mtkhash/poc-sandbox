// day59 ステップ1: 再起動の間に負荷をかけ、失敗した要求を1件ずつ記録する。
//   Go 側: GET /timeline（RATE_GET）と POST /posts（RATE_POST）を開いたモデルで。GO は api 直（:8101）か lb（:8103）
//   画面: edge 経由の GET /（RATE_WEB、BFF の Cookie。BFF → Go の失敗が利用者にどう見えるか）
//   k6 run -e GO=http://127.0.0.1:8101 -e COOKIE="$(node ../../day057/lab/cookie.mjs)" --console-output=fail.log step1.js
import http from "k6/http";
import exec from "k6/execution";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const WEB = __ENV.WEB || "http://localhost:8100";
const DUR = __ENV.DURATION || "30s";
const s = (fn, rate) => ({ executor: "constant-arrival-rate", exec: fn, rate, timeUnit: "1s", duration: DUR,
  preAllocatedVUs: 50, maxVUs: 300 });

export const options = {
  setupTimeout: "60s",
  scenarios: {
    get: s("get", Number(__ENV.RATE_GET || 180)),
    post: s("post", Number(__ENV.RATE_POST || 20)),
    web: s("web", Number(__ENV.RATE_WEB || 20)),
  },
  summaryTrendStats: ["count", "med", "p(99)", "max"],
  thresholds: { "http_reqs{kind:get}": [], "http_reqs{kind:post}": [], "http_reqs{kind:web}": [] },
};

// ログインの IP ごとの上限（続けて 20 回）に収まるよう 20 人
export function setup() {
  const tokens = [];
  for (let i = 1; i <= 20; i++) {
    const r = http.post(`${GO}/tokens`, JSON.stringify({ name: `load${String(i).padStart(4, "0")}`, password: "load-password-day57-xyz" }),
      { headers: { "Content-Type": "application/json" } });
    if (r.status !== 200) throw new Error(`login ${i}: ${r.status}`);
    tokens.push(r.json("accessToken"));
  }
  return { tokens };
}

const tok = (d) => d.tokens[exec.vu.idInTest % d.tokens.length];
function rec(kind, r, ok) {
  if (r.status === ok) return;
  console.log(JSON.stringify({ end: Date.now(), kind, status: r.status, code: r.error_code, err: r.error, ms: Math.round(r.timings.duration) }));
}

export function get(d) {
  rec("get", http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${tok(d)}` }, tags: { kind: "get" } }), 200);
}
export function post(d) {
  rec("post", http.post(`${GO}/posts`, JSON.stringify({ body: `day59 ${exec.scenario.iterationInTest}` }),
    { headers: { Authorization: `Bearer ${tok(d)}`, "Content-Type": "application/json" }, tags: { kind: "post" } }), 201);
}
// 画面は殻を先に 200 で送り、タイムラインは後から流す（Cache Components）。Go に繋げなくても 200 なので、
// 投稿の本文（day59 の投稿か種の「の投稿」）が入っているかでも見る。なければ status を 1200 として記録する
export function web() {
  const r = http.get(`${WEB}/`, { headers: { Cookie: __ENV.COOKIE }, redirects: 0, tags: { kind: "web" } });
  const body = r.body || "";
  const ok = r.status === 200 && (body.includes("day59 ") || body.includes("の投稿"));
  if (r.status === 200 && !ok) {
    console.log(JSON.stringify({ end: Date.now(), kind: "web", status: 1200, code: 0, err: body.includes("digest") ? "no posts (digest)" : "no posts", ms: Math.round(r.timings.duration) }));
    return;
  }
  rec("web", r, 200);
}
