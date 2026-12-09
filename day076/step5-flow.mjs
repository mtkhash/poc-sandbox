// day76 ステップ5 A: 画面（edge 8100 → BFF → Go）で、登録 → タイムライン → 投稿 → 読み直し → 別のブラウザでログイン が通るか。
// 使い方: node day076/step5-flow.mjs <ラベル>。Playwright は day056/lab のものを使う
import { chromium } from "../day056/lab/node_modules/playwright/index.mjs";

const WEB = "http://localhost:8100";
const label = process.argv[2] ?? "";
const name = `d76${Date.now().toString(36)}`;
const pw = `${name}-password-day76-xyz`;
const rows = [];
const browser = await chromium.launch();

async function step(what, fn) {
  try {
    const r = await fn();
    rows.push({ label, what, ok: true, ...r });
  } catch (e) {
    rows.push({ label, what, ok: false, err: String(e.message).split("\n")[0].slice(0, 160) });
  }
}

// 1つのページで、Go を呼んだ応答（画面の HTML・Server Action）の状態を集める
const page = await browser.newPage();
const statuses = [];
page.on("response", (r) => { if (r.url().startsWith(WEB) && !r.url().includes("/_next/static")) statuses.push(r.status()); });

await step("登録", async () => {
  const res = await page.goto(`${WEB}/register`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="displayName"]', name);
  await page.fill('input[name="password"]', pw);
  await page.click('button:has-text("登録する")');
  await page.waitForURL(`${WEB}/`, { timeout: 10000 });
  return { status: res.status(), url: page.url() };
});
await step("タイムライン", async () => {
  const res = await page.goto(`${WEB}/`);
  await page.waitForSelector('textarea[name="body"]', { timeout: 10000 });
  return { status: res.status() };
});
await step("投稿", async () => {
  const body = `day76 ${label} ${name}`;
  await page.fill('textarea[name="body"]', body);
  await page.click('button:has-text("投稿する")');
  await page.waitForSelector(`text=${body}`, { timeout: 10000 });
  return {};
});
await step("読み直し", async () => {
  const res = await page.goto(`${WEB}/`);
  await page.waitForSelector(`text=day76 ${label} ${name}`, { timeout: 10000 });
  return { status: res.status() };
});
await step("別のブラウザでログイン", async () => {
  const p2 = await browser.newPage();
  await p2.goto(`${WEB}/login`);
  await p2.fill('input[name="name"]', name);
  await p2.fill('input[name="password"]', pw);
  await p2.click('button:has-text("ログイン")');
  await p2.waitForURL(`${WEB}/`, { timeout: 10000 });
  const res = await p2.goto(`${WEB}/u/${name}`);
  return { status: res.status() };
});
await browser.close();
for (const r of rows) console.log(JSON.stringify(r));
console.log(JSON.stringify({ label, responses: statuses.reduce((m, s) => ({ ...m, [s]: (m[s] ?? 0) + 1 }), {}) }));
