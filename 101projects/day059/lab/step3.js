// day59 ステップ3: web の再起動の間、画面（edge 経由の GET /、Cookie 付き）に開いたモデルで負荷をかけ、失敗を1件ずつ記録する。
//   k6 run -e COOKIE="$(cat cookie.txt)" --console-output=fail.log step3.js
// 失敗: 200 以外（502 など・接続エラーは status 0）、200 でも投稿がない（1200）、200 でも </html> で終わらない＝途中で切れた（1201）
import http from "k6/http";

const WEB = __ENV.WEB || "http://localhost:8100";
export const options = {
  scenarios: {
    web: { executor: "constant-arrival-rate", exec: "web", rate: Number(__ENV.RATE_WEB || 20), timeUnit: "1s",
      duration: __ENV.DURATION || "30s", preAllocatedVUs: 50, maxVUs: 300 },
  },
  summaryTrendStats: ["count", "med", "p(99)", "max"],
};

export function web() {
  const start = Date.now();
  const r = http.get(`${WEB}/`, { headers: { Cookie: __ENV.COOKIE }, redirects: 0 });
  const body = r.body || "";
  let status = r.status, err = r.error;
  if (r.status === 200 && !body.trimEnd().endsWith("</html>")) { status = 1201; err = `truncated ${body.length}B`; }
  else if (r.status === 200 && !(body.includes("day59 ") || body.includes("の投稿"))) { status = 1200; err = body.includes("digest") ? "no posts (digest)" : "no posts"; }
  if (status === 200) return;
  console.log(JSON.stringify({ start, end: Date.now(), status, code: r.error_code, err, ms: Math.round(r.timings.duration) }));
}
