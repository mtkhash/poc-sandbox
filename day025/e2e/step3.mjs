// day25 ステップ3: トークンの組の置き場所（BFF の表 / 暗号化した Cookie）で、ログアウトの効き方と同時の更新を比べる
// 前提: ACCESS_TTL=40s で api を起動（更新は期限の30秒前からなので、発行の10秒後から更新が走る）
// docker run --rm -v "$PWD/e2e":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step3.mjs'
import net from "node:net";
import { chromium } from "playwright";

net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const browser = await chromium.launch();

async function login() {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${APP}/login`);
  await page.fill('input[name="name"]', "carol");
  await page.fill('input[name="password"]', "carol-password-1");
  await page.click("button:has-text('ログイン')");
  await page.waitForURL(`${APP}/`);
  const t0 = Date.now();
  const c = (await ctx.cookies())[0];
  return { ctx, page, cookie: `${c.name}=${c.value}`, t0 };
}
// 写した Cookie で、ブラウザを使わずに / を開く（Cookie を盗んだ人の想定）
async function open(cookie) {
  const r = await fetch(`${APP}/`, { headers: { cookie }, redirect: "manual" });
  const set = r.headers.get("set-cookie");
  return { status: r.status, set: set ? (set.includes("Max-Age=0") || set.includes("Expires=Thu, 01 Jan 1970") ? "消す" : "新しい値") : "なし", setValue: set?.split(";")[0] };
}
const fmt = (o) => `${o.status}${o.status === 307 ? "（/login へ）" : ""} Set-Cookie: ${o.set}`;

const s = await login();
console.log("Cookie:", s.cookie.split("=")[0], `${s.cookie.length - s.cookie.indexOf("=") - 1}文字`);

console.log("== ログアウトした後に、写しておいた Cookie で開く");
await s.page.click("button:has-text('ログアウト')");
await s.page.waitForURL(`${APP}/login`);
console.log(`  ${((Date.now() - s.t0) / 1000).toFixed(0)}秒後:`, fmt(await open(s.cookie)));
await sleep(Math.max(0, s.t0 + 12_000 - Date.now()));
console.log(`  ${((Date.now() - s.t0) / 1000).toFixed(0)}秒後（更新が走る）:`, fmt(await open(s.cookie)));
await s.ctx.close();

console.log("== 期限の近い Cookie で、同時に5本開く");
const r = await login();
await sleep(Math.max(0, r.t0 + 11_000 - Date.now()));
const results = await Promise.all([1, 2, 3, 4, 5].map(() => open(r.cookie)));
results.forEach((o, i) => console.log(`  ${i + 1}:`, fmt(o)));
// ブラウザは、最後に届いた Set-Cookie を残す。新しい値を受け取った応答の Cookie で、もう一度開く
const got = results.filter((o) => o.set === "新しい値");
for (const [i, o] of got.entries()) console.log(`  新しい値 ${i + 1} でもう一度:`, fmt(await open(o.setValue)));
await sleep(Math.max(0, r.t0 + 25_000 - Date.now()));
for (const [i, o] of got.entries()) console.log(`  新しい値 ${i + 1} で、それが更新の時期に入った後:`, fmt(await open(o.setValue)));
await browser.close();
process.exit(0);
