// ステップ3: UTM。同じブラウザ（同じ _ga）で、A=newsletter → B=x（同じセッション）→ C=UTM もリファラもない2つ目のセッション
// C の前に、MODE=clear はセッションの Cookie（_ga_<ID>）だけを消す、MODE=wait は空のページで 31 分待ってセッションを切らす
// clear では gtag.js が C を「初めて」（_fv=1・sct=1）と送ったので、本物の条件の wait を正とする
// 送った page_view の中身（URL・リファラ・セッションの印）を並べる。GA の参照元はレポートで後から見る（day78）
import fs from "node:fs";
import { chromium } from "playwright";
import { recordCollect } from "./collect.js";

const GA_ID = process.env.GA_ID;
const MODE = process.env.MODE || "wait";
const camp = process.env.CAMPAIGN || "day78s3c";
const base = "http://localhost:3000/";
const visits = [
  ["A", `${base}?utm_source=newsletter&utm_medium=email&utm_campaign=${camp}`],
  ["B", `${base}?utm_source=x&utm_medium=social&utm_campaign=${camp}`],
  // UTM ではないクエリ。レポートの「ページの場所」で C を見分けるため
  ["C", `${base}?visit=${process.env.VISIT_C || "C3"}`],
];
let start = 0;
const browser = await chromium.launch({ headless: false });
const context = await browser.newContext();
const hits = recordCollect(context, () => start);
const page = await context.newPage();
const rows = [];
start = Date.now();
for (const [name, url] of visits) {
  if (name === "C") {
    // 先にページから離れる。離れる瞬間に gtag.js が _ga_<ID> を書き戻すため（最初はこれで同じセッションのままだった）
    await page.goto("about:blank");
    if (MODE === "clear") await context.clearCookies({ name: `_ga_${GA_ID.slice(2)}` });
    else await new Promise((r) => setTimeout(r, 31 * 60_000));
  }
  const n = hits.length;
  // goto はリファラを付けない（アドレス欄に打ったのと同じ）
  await page.goto(url);
  await page.waitForTimeout(10_000);
  const pv = hits.slice(n).flatMap((h) => h.events).find((e) => e.en === "page_view");
  const cookies = Object.fromEntries((await context.cookies()).map((c) => [c.name, c.value]));
  rows.push({ visit: name, at: new Date().toTimeString().slice(0, 5), dl: pv?.dl, dr: pv?.dr ?? "", sid: pv?.sid, sct: pv?.sct, _fv: pv?._fv ?? "", _ss: pv?._ss ?? "", cid: pv?.cid, ga_s: cookies[`_ga_${GA_ID.slice(2)}`] });
}
await page.close({ runBeforeUnload: true });
await new Promise((r) => setTimeout(r, 3000));
await browser.close();
fs.mkdirSync("out", { recursive: true });
fs.writeFileSync(`out/step3-${MODE}-${Date.now()}.json`, JSON.stringify({ rows, hits }, null, 2));
console.table(rows);
