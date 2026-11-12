// day56 ステップ1: いいねの POST から、SSE で知らせが届くまでの時間を、経路ごとに測る。
//   node step1.mjs          … Go に直・edge → BFF → Go（素の fetch と、ブラウザと同じ Accept-Encoding 付き）
//   node step1.mjs idle     … 何も送らずに開いたままにして、いつ切れるか（edge 経由と直）
// ステップ7で LAB_SSE を外した。溜めない印なし（LAB_SSE=raw）で流す時は、ステップ1のコミット（ef66027）に戻す。
import { GO, WEB, call, cookie, login, median, open, sleep } from "./lib.mjs";

const alice = await login("d56alice"); // 知らせを受ける人（投稿を書いた人）
const bob = await login("d56bob"); // いいねする人
const aliceCookie = await cookie("d56alice");

if (process.argv[2] === "idle") {
  const routes = { "Go に直": [`${GO}/events`, { Authorization: `Bearer ${alice}` }], "edge 経由": [`${WEB}/api/events`, { Cookie: aliceCookie }] };
  const all = Object.entries(routes).map(async ([name, [url, h]]) => {
    const s = await open(url, h, () => {});
    const r = await Promise.race([s.closed, sleep(150_000).then(() => ({ how: "150 秒まで続いた" }))]);
    s.close();
    console.log(`${name}: ${r.how}${r.at ? ` ${(r.at / 1000).toFixed(1)} 秒` : ""}`);
  });
  await Promise.all(all);
  process.exit(0);
}

const { body: p } = await call("POST", "/posts", { body: `day56 ${Date.now()}` }, alice);

async function measure(name, url, headers, n = 30) {
  let waiting = null; // { t0, resolve }
  const chunks = [];
  const s = await open(url, headers, (at, text) => {
    chunks.push(text);
    if (waiting && text.includes("event: like")) {
      waiting.resolve(at - waiting.t0);
      waiting = null;
    }
  });
  const ms = [];
  let lost = 0;
  for (let i = 0; i < n; i++) {
    await call("DELETE", `/posts/${p.id}/like`, undefined, bob);
    const got = new Promise((resolve) => (waiting = { t0: performance.now(), resolve }));
    await call("PUT", `/posts/${p.id}/like`, undefined, bob);
    const r = await Promise.race([got, sleep(2000).then(() => null)]);
    if (r === null) lost++;
    else ms.push(r);
  }
  const late = await Promise.race([s.closed, sleep(1000).then(() => null)]); // 2秒で届かなかった分が、後からまとめて来るか
  s.close();
  const h = s.info.headers;
  const total = chunks.join("").split("event: like").length - 1;
  console.log(
    `${name}: 応答のヘッダーまで ${s.info.headersAt.toFixed(0)}ms・届く中央値 ${ms.length ? median(ms).toFixed(1) + "ms" : "—"}（最大 ${ms.length ? Math.max(...ms).toFixed(1) : "—"}）・2秒で届かなかった ${lost}/${n}・最後に届いた合計 ${total}` +
      `・Content-Encoding=${h["content-encoding"] ?? "なし"}・X-Accel-Buffering=${h["x-accel-buffering"] ?? "なし"}${late ? "" : ""}`,
  );
}

await measure("Go に直", `${GO}/events`, { Authorization: `Bearer ${alice}` });
await measure("edge → BFF → Go", `${WEB}/api/events`, { Cookie: aliceCookie, "Accept-Encoding": "identity" });
await measure("edge → BFF → Go（gzip を受ける）", `${WEB}/api/events`, { Cookie: aliceCookie, "Accept-Encoding": "gzip, deflate, br" });
process.exit(0);
