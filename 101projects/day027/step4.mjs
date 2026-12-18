// day27 ステップ4: 内部の口が最新の形（likes）になった後も、BFF の画面でいいねが数えられるか
// docker run --rm -v "$PWD/day027":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step4.mjs'
import net from "node:net";
import { chromium } from "playwright";

net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";

const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${APP}/register`);
await page.fill('input[name="name"]', `like${Date.now() % 100000}`);
await page.fill('input[name="displayName"]', "いいね");
await page.fill('input[name="password"]', "like-password-1");
await page.click("button:has-text('登録する')");
await page.waitForURL(`${APP}/`);
await page.waitForLoadState("networkidle");
await page.fill("textarea[name=body]", "版を変えた後の投稿");
await page.click("button:has-text('投稿する')");
const like = page.locator(".post-actions button[aria-pressed]").first();
await like.waitFor();
console.log("投稿の直後:", await like.textContent(), "aria-pressed =", await like.getAttribute("aria-pressed"));
await like.click();
await page.locator(".post-actions button[aria-pressed=true]").first().waitFor();
console.log("いいねの後:", await like.textContent(), "aria-pressed =", await like.getAttribute("aria-pressed"));
await browser.close();
process.exit(0);
