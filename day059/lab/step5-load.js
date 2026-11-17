// day59 ステップ5: CSP の有無・方式で、ページの速さが変わるか。20 VU・15 秒、閉じたモデル
//   k6 run -e PATH_=/ -e COOKIE="$(cat cookie.txt)" step5-load.js
import http from "k6/http";
export const options = { vus: 20, duration: "15s", summaryTrendStats: ["med", "p(99)", "max"] };
export default function () {
  http.get(`http://localhost:8100${__ENV.PATH_}`, { headers: __ENV.COOKIE ? { Cookie: __ENV.COOKIE } : {}, redirects: 0 });
}
