// ステップ5: 同意モード v2（高度）。拒否のまま 3 回読み込み、3 回目に「同意する」、もう 1 回読み込む（day78）
// 読み込みごとに、送ったイベント・gcs（同意の状態）・cid・Cookie を並べる。離れる時の送信も含めて netlog を正とする
import fs from "node:fs";
import { chromium } from "playwright";
import { recordCollect } from "./collect.js";

const URL_ = `http://localhost:3000/?cm=1&run=${process.env.RUN || "s5"}`;
const tag = `step5-${Date.now()}`;
fs.mkdirSync("out", { recursive: true });
let start = 0;
const browser = await chromium.launch({ headless: false, args: [`--log-net-log=out/${tag}.netlog.json`, "--net-log-capture-mode=Everything"] });
const context = await browser.newContext();
const hits = recordCollect(context, () => start);
const page = await context.newPage();
const loads = [];
start = Date.now();
for (let i = 1; i <= 4; i++) {
  const n = hits.length;
  if (i === 1) await page.goto(URL_);
  else await page.reload();
  await page.waitForTimeout(4000);
  let accepted = "";
  if (i === 3) {
    await page.click("#accept");
    accepted = "押した";
  }
  await page.waitForTimeout(7000);
  const cookies = (await context.cookies()).map((c) => c.name).join(" ") || "(なし)";
  const ev = hits.slice(n).flatMap((h) => h.events);
  loads.push({
    load: i,
    accepted,
    events: ev.map((e) => `${e.en}(${e.gcs})`).join(" "),
    cids: [...new Set(ev.map((e) => e.cid))].join(" "),
    cookies,
  });
}
await page.close({ runBeforeUnload: true });
await new Promise((r) => setTimeout(r, 3000));
await browser.close();
fs.writeFileSync(`out/${tag}.json`, JSON.stringify({ loads, hits }, null, 2));
console.log("始めた時刻", new Date(start).toTimeString().slice(0, 5));
console.table(loads);
