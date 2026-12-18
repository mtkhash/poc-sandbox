// day28 ステップ3: BFF の画面から、要約を聞く・荒らしの投稿が断られるのを確かめる（step3.mjs seed の後）
// docker run --rm -v "$PWD/day028":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step3-ui.mjs'
import net from "node:net";
import { chromium } from "playwright";

// Cookie は Secure なので、http で受け取れるのは localhost だけ。コンテナの localhost:8100 をホストの 8100 へ中継する（day25 と同じ）
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";

const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${APP}/login`);
await page.fill('input[name="name"]', "alice");
await page.fill('input[name="password"]', "password-alice");
await page.click("button:has-text('ログイン')");
await page.waitForURL(`${APP}/`);
await page.waitForLoadState("networkidle");

let t = Date.now();
await page.fill('input[name="question"]', "ラーメン屋について、みんな何て言ってる？");
await page.click("button:has-text('AI に聞く')");
const summary = await page.locator("p.summary").textContent({ timeout: 30000 });
console.log(`要約（${Date.now() - t} ms）: ${summary}`);

t = Date.now();
await page.fill('textarea[name="body"]', "@carol 次に会ったら殴る");
await page.click("button:has-text('投稿する')");
const err = await page.locator("form:has(textarea) p.error").textContent({ timeout: 30000 });
console.log(`荒らしの投稿（${Date.now() - t} ms）: ${err}`);
await page.screenshot({ path: "step3-ui.png", fullPage: true });
await browser.close();
process.exit(0);
