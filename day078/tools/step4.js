// ステップ4: SPA の遷移（SNS の Next.js）で page_view がいくつ送られるか（day78）
// ログインしていない状態で /login を開き、ヘッダーの <Link> で「登録」→「ログイン」、ブラウザの「戻る」。URL が変わるのは3回
// page_view ごとに、送った時刻・URL（dl）・タイトル（dt）を出す。CSP の違反もコンソールから拾う
import fs from "node:fs";
import { chromium } from "playwright";
import { recordCollect, readNetlog } from "./collect.js";

const LABEL = process.env.LABEL || "auto";
const tag = `step4-${LABEL}-${Date.now()}`;
fs.mkdirSync("out", { recursive: true });
const netlog = `out/${tag}.netlog.json`;
let start = 0;
const browser = await chromium.launch({ headless: false, args: [`--log-net-log=${netlog}`, "--net-log-capture-mode=Everything"] });
const context = await browser.newContext();
const hits = recordCollect(context, () => start);
const page = await context.newPage();
const csp = [];
page.on("console", (m) => m.text().includes("Content Security Policy") && csp.push(m.text().slice(0, 160)));
const steps = [];
const mark = async (what) => steps.push({ what, ms: Date.now() - start, url: page.url().replace("http://localhost:8100", ""), title: await page.title() });

start = Date.now();
await page.goto("http://localhost:8100/login");
await page.waitForTimeout(3000);
await mark("読み込み");
let reloads = 0;
page.on("load", () => reloads++);
await page.click('header a[href="/register"]');
await page.waitForURL("**/register");
await page.waitForTimeout(3000);
await mark("Link で /register");
await page.click('header a[href="/login"]');
await page.waitForURL("**/login");
await page.waitForTimeout(3000);
await mark("Link で /login");
await page.goBack();
await page.waitForTimeout(3000);
await mark("戻る");
await page.waitForTimeout(6000); // 溜めて送る分（ステップ2の約 5 秒）を待つ
await page.close({ runBeforeUnload: true });
await new Promise((r) => setTimeout(r, 3000));
await browser.close();

const pv = hits.flatMap((h) => h.events.map((e) => ({ ...e, ms: h.ms }))).filter((e) => e.en === "page_view");
const rows = pv.map((e) => ({ ms: e.ms, dl: e.dl?.replace(/^https?:\/\/[^/]+/, ""), dt: e.dt, dr: e.dr?.replace(/^https?:\/\/[^/]+/, "") ?? "" }));
const sentAll = readNetlog(netlog).map((q) => q.en ?? "(本文)");
fs.writeFileSync(`out/${tag}.json`, JSON.stringify({ steps, rows, reloads, csp, hits, sentAll }, null, 2));
console.table(steps);
console.log("ページの読み直し（load）の回数:", reloads);
console.log("page_view:", rows.length);
console.table(rows);
console.log("netlog の en:", sentAll.join(", "));
console.log("CSP の違反:", csp.length, csp.slice(0, 3));
