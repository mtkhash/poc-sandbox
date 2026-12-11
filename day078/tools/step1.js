// ステップ1: 初めての訪問で、何がいつ送られるか（day78）
// 新しいプロファイルで開き、10 秒何もしないで離れる。LEAVE=close でタブを閉じる、LEAVE=nav で別のページへ移る
// Playwright の記録と、Chromium の netlog（離れる時の送信も入る）を並べる
import fs from "node:fs";
import { chromium } from "playwright";
import { recordCollect, summarize, readNetlog } from "./collect.js";

const LEAVE = process.env.LEAVE || "close";
const tag = `step1-${LEAVE}-${Date.now()}`;
fs.mkdirSync("out", { recursive: true });
const netlog = `out/${tag}.netlog.json`;
let start = 0;
// HEADED=1 で画面ありのブラウザ。ヘッドレスは User-Agent が HeadlessChrome になり、GA4 がボットとして捨てる
const browser = await chromium.launch({ headless: !process.env.HEADED, args: [`--log-net-log=${netlog}`, "--net-log-capture-mode=Everything"] });
const context = await browser.newContext();
const hits = recordCollect(context, () => start);
const page = await context.newPage();
start = Date.now();
await page.goto("http://localhost:3000/");
await page.waitForTimeout(10_000);
const cookies = (await context.cookies()).map((c) => ({ name: c.name, value: c.value, days: Math.round((c.expires * 1000 - Date.now()) / 864e5) }));
if (LEAVE === "nav") await page.goto("about:blank");
else await page.close({ runBeforeUnload: true });
await new Promise((r) => setTimeout(r, 3000));
await browser.close();

const sent = readNetlog(netlog).map((q) => ({ _s: q._s, en: q.en, _fv: q._fv, _ss: q._ss, _et: q._et, seg: q.seg, sct: q.sct, tfd: q.tfd }));
fs.writeFileSync(`out/${tag}.json`, JSON.stringify({ hits, sent, cookies }, null, 2));
console.log("Playwright の request で見えたもの");
console.table(summarize(hits));
console.log("netlog（実際に送られたもの。tfd = ページを開いてからの ms）");
console.table(sent);
console.table(cookies);
