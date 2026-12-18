// ステップ2: カスタムイベント（qr_generate）がいつ、いくつのリクエストで送られるか（day78）
// 画面ありで開いて 3 秒待ち、1 秒おきに「生成」を 5 回押し、10 秒待ってタブを閉じる
// 押した時刻と、/g/collect の時刻・中のイベントを並べる。離れる時の送信は netlog から足す
import fs from "node:fs";
import { chromium } from "playwright";
import { recordCollect, summarize, readNetlog } from "./collect.js";

const CLICKS = Number(process.env.CLICKS || 5);
const GAP = Number(process.env.GAP || 1000);
const tag = `step2-${CLICKS}x${GAP}-${Date.now()}`;
fs.mkdirSync("out", { recursive: true });
const netlog = `out/${tag}.netlog.json`;
let start = 0;
const browser = await chromium.launch({ headless: false, args: [`--log-net-log=${netlog}`, "--net-log-capture-mode=Everything"] });
const context = await browser.newContext();
const hits = recordCollect(context, () => start);
const page = await context.newPage();
start = Date.now();
await page.goto("http://localhost:3000/");
await page.waitForTimeout(3000);
const clicks = [];
for (let i = 0; i < CLICKS; i++) {
  await page.fill("#text", `https://example.com/${i}`);
  clicks.push(Date.now() - start);
  await page.click("button[type=submit]");
  await page.waitForTimeout(GAP);
}
// AFTER（ms）: 最後に押してから閉じるまで。0 なら、押した 1 秒後（GAP）に閉じる＝送る前の 5 秒の中
await page.waitForTimeout(Number(process.env.AFTER ?? 10_000));
await page.close({ runBeforeUnload: true });
await new Promise((r) => setTimeout(r, 3000));
await browser.close();

const sent = readNetlog(netlog).map((q) => ({ _s: q._s, en: q.en ?? "(本文に入っている)", _et: q._et, tfd: q.tfd }));
fs.writeFileSync(`out/${tag}.json`, JSON.stringify({ clicks, hits, sent }, null, 2));
console.log("押した時刻(ms)", clicks.join(", "));
console.log("Playwright で見えたもの（本文の行も分けて出す）");
console.table(summarize(hits));
console.log("netlog の URL（離れる時の分を含む）");
console.table(sent);
