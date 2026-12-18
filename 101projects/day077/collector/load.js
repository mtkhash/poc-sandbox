// day77 ステップ2: edge 経由で画面（GET /、SSR。web → api の2つのサービスをまたぐ）をちょうど N 回開く
//   k6 run -e COOKIE="$(node cookie.mjs)" -e N=200 load.js
import http from "k6/http";
import { check } from "k6";

const WEB = __ENV.WEB || "http://localhost:8100";
export const options = {
  scenarios: { load: { executor: "shared-iterations", vus: 4, iterations: Number(__ENV.N || 200), maxDuration: "5m" } },
};
export default function () {
  const r = http.get(`${WEB}/`, { headers: { Cookie: __ENV.COOKIE }, redirects: 0 });
  check(r, { "200": (x) => x.status === 200 });
}
