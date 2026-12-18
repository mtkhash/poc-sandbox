// day57 ステップ1: 1 VU でタイムラインを叩く。最初の2秒（warmup）は捨て、measure の 10 秒だけを数える
//   k6 run -e TARGET=go step1.js                 Go に直（GET /timeline、JWT）
//   k6 run -e TARGET=edge -e COOKIE="$(node cookie.mjs)" step1.js   edge 経由（GET /、SSR の画面、BFF の Cookie）
import http from "k6/http";
import { check } from "k6";

const TARGET = __ENV.TARGET || "go";
const GO = __ENV.GO || "http://127.0.0.1:8101";
const WEB = __ENV.WEB || "http://localhost:8100";

export const options = {
  scenarios: {
    warmup: { executor: "constant-vus", vus: 1, duration: "2s", tags: { phase: "warmup" } },
    measure: { executor: "constant-vus", vus: 1, duration: __ENV.DURATION || "10s", startTime: "2s", tags: { phase: "measure" } },
  },
  summaryTrendStats: ["count", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
  // 段ごとの集計を出すため、しきい値を空で置く（合否には使わない）
  thresholds: {
    "http_req_duration{phase:measure}": [],
    "http_reqs{phase:measure}": [],
    "http_req_failed{phase:measure}": [],
  },
};

export function setup() {
  if (TARGET !== "go") return {};
  const r = http.post(`${GO}/tokens`, JSON.stringify({ name: "load0001", password: "load-password-day57-xyz" }), {
    headers: { "Content-Type": "application/json" },
  });
  if (r.status !== 200) throw new Error(`login: ${r.status}`);
  return { token: r.json("accessToken") };
}

export default function (data) {
  const r =
    TARGET === "go"
      ? http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${data.token}` } })
      : http.get(`${WEB}/`, { headers: { Cookie: __ENV.COOKIE }, redirects: 0 });
  check(r, { "200": (x) => x.status === 200 });
}
