// day27 ステップ1: BFF の設定画面から API キーを発行・取り消し、そのキーで Go を直接呼ぶ
// docker run --rm -v "$PWD/day027":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step1.mjs'
import net from "node:net";
import { chromium } from "playwright";

// Cookie は Secure なので、http で受け取れるのは localhost だけ。コンテナの localhost:8100 をホストの 8100 へ中継する（day25 と同じ）
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";
const GO = "http://host.docker.internal:8101"; // 外の利用者は、BFF を通らずに Go を呼ぶ
const goMe = async (key) => {
  const r = await fetch(`${GO}/v1/me`, { headers: { Authorization: `Bearer ${key}` } });
  return `${r.status} ${r.ok ? (await r.json()).name : ""}`;
};

const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${APP}/register`);
const me = `carol${Date.now() % 100000}`; // 何度でも流せるように、毎回違う名前
await page.fill('input[name="name"]', me);
await page.fill('input[name="displayName"]', "carol さん");
await page.fill('input[name="password"]', "carol-password-1");
await page.click("button:has-text('登録する')");
await page.waitForURL(`${APP}/`);

await page.goto(`${APP}/settings`, { waitUntil: "networkidle" }); // ハイドレーションの前にチェックを外すと、元に戻される
await page.fill('input[name="name"]', "範囲なし");
await page.uncheck('input[name="read"]');
await page.click("button:has-text('発行する')");
console.log("範囲を1つも選ばずに発行:", await page.locator("form:has(input[name=read]) .error").allTextContents());

await page.check('input[name="read"]');
await page.fill('input[name="name"]', "読むだけのスクリプト");
await page.click("button:has-text('発行する')");
const key = (await page.locator(".secret").textContent()).trim();
console.log("発行した:", `${key.slice(0, 12)}…（${key.length}文字）`, "/", await page.locator(".ok").last().textContent());
console.log("一覧:", await page.locator("li.post").allInnerTexts());

console.log("そのキーで Go の GET /v1/me:", await goMe(key));
await page.reload();
const html = await page.content();
console.log("開き直した画面の HTML にキーがあるか:", html.includes(key), "・先頭はあるか:", html.includes(key.slice(0, 12)));
console.log("一覧（使った後）:", (await page.locator("li.post .muted").first().textContent()));

await page.click("li.post button:has-text('取り消す')");
await page.locator("li.post:has-text('取り消し済み')").waitFor();
console.log("取り消した後の一覧:", await page.locator("li.post .muted").allTextContents());
console.log("取り消した後に Go の GET /v1/me:", await goMe(key));
await browser.close();
process.exit(0);
