// day55 ステップ6: 画面から画像を2枚選んで投稿し、通った経路と、出た画像を見る。HEADED=1 で実際の画面に出す
import { chromium } from "playwright";
import path from "node:path";

const WEB = "http://localhost:8100";
const IMG = path.resolve(import.meta.dirname, "../makeimg/out");
const browser = await chromium.launch({ headless: !process.env.HEADED });
const page = await browser.newPage();

await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', "day55user");
await page.fill('input[name="password"]', "day55-upload-password-xyz");
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);

// ここから後の通信を記録する（どこへ・何を・何バイト送ったか）
const log = [];
const t00 = Date.now();
page.on("response", (res) => {
  const req = res.request();
  const u = new URL(req.url());
  if (u.pathname.startsWith("/_next/static") || req.method() === "GET") return; // 送った物だけ（画像の GET は後で数える）
  const action = req.headers()["next-action"] ? "Server Action" : "";
  log.push({ at: Date.now() - t00, method: req.method(), host: u.host, path: u.pathname.replace(/[0-9a-f-]{36}/g, "…") + (action && `（${action}）`), status: res.status(), sent: req.postDataBuffer()?.length ?? 0 });
});

const body = `day55 画面から ${Date.now()}`;
await page.fill('textarea[name="body"]', body);
await page.setInputFiles('input[name="files"]', [path.join(IMG, "exif.jpg"), path.join(IMG, "photo.png")]);
const t0 = Date.now();
log.length = 0;
await page.click('button:has-text("投稿する")');
const post = page.locator("li.post", { hasText: body });
await post.waitFor();
const imgs = post.locator(".post-media img");
await imgs.nth(1).evaluate((i) => i.complete || new Promise((r) => (i.onload = r)));
const took = Date.now() - t0;

const shown = await imgs.evaluateAll((els) => els.map((i) => ({ natural: `${i.naturalWidth}×${i.naturalHeight}`, host: new URL(i.src).host })));
console.log(`投稿してから画像が出るまで ${took}ms`);
console.log("出た画像:", JSON.stringify(shown));
await page.waitForTimeout(500);
console.log("| 時刻 | 方法 | 宛先 | パス | 状態 | 送ったバイト |");
console.log("|---|---|---|---|---|---|");
for (const r of log) console.log(`| ${r.at - (log[0]?.at ?? 0)}ms | ${r.method} | ${r.host} | ${r.path} | ${r.status} | ${r.sent} |`);
// 読み直す。区切り（1時間）の中なので同じ URL になり、画像はブラウザのキャッシュから出るはず（transferSize が 0）
// 別のオリジンの画像は、Timing-Allow-Origin がないと transferSize が常に 0 なので、Chrome の口（CDP）で、どこから出たかを見る
const cdp = await page.context().newCDPSession(page);
await cdp.send("Network.enable");
const from = {};
cdp.on("Network.requestServedFromCache", (e) => (from[e.requestId] = "メモリ・ディスクのキャッシュ"));
cdp.on("Network.responseReceived", (e) => {
  if (!e.response.url.includes("/sns-media/")) return;
  from[e.requestId] ??= e.response.fromDiskCache ? "ディスクのキャッシュ" : `ストレージ（${e.response.status}）`;
  from[e.requestId] += ` ${e.response.url.split("?")[0].split("/").pop()}`;
});
const before = await imgs.evaluateAll((els) => els.map((i) => i.src));
await page.reload();
const again = page.locator("li.post", { hasText: body }).locator(".post-media img");
await again.nth(1).evaluate((i) => i.complete || new Promise((r) => (i.onload = r)));
const after = await again.evaluateAll((els) => els.map((i) => i.src));
await page.waitForTimeout(300);
const seen = Object.values(from).filter((v) => v.includes(".")).slice(0, 4);
console.log(`読み直し: 同じ URL ${JSON.stringify(before) === JSON.stringify(after)}、画像の出どころ ${JSON.stringify(seen)}`);
await page.screenshot({ path: path.join(import.meta.dirname, "post.png"), clip: await page.locator("li.post", { hasText: body }).boundingBox() });
await browser.close();
