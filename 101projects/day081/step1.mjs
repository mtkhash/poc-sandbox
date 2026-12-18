// ステップ1: 遅い回線でホームを開き、投稿が見えるまでと、投稿のボタンが効くまで（hydration）を測る
import { BASE, MARKS, NET, STATE, ensureUser, launch, throttle } from "./lib.mjs";

const browser = await launch();
const { ctx, page } = await ensureUser(browser, "d81a");
// 投稿を 20 件にしておく（ホームの 1 ページ分）
const have = await page.locator(".post").count();
for (let i = have; i < 20; i++) {
  await page.fill('textarea[name="body"]', `day81 の投稿 ${i + 1}。遅い回線でも読めるか`);
  await page.click('button:has-text("投稿する")');
  await page.waitForFunction((n) => document.querySelectorAll(".post").length > n, i);
}
await ctx.close();

const rows = [];
// CPU は Emulation.setCPUThrottlingRate の倍率（4 = 4 倍遅い。古い端末の代わり）
for (const [name, cpu] of [["normal", 1], ["slow4g", 1], ["slow3g", 1], ["normal", 4], ["slow3g", 4]]) {
  for (let run = 0; run < 3; run++) {
    const c = await browser.newContext({ storageState: STATE });
    const p = await c.newPage();
    await p.addInitScript(MARKS);
    const cdp = await throttle(p, NET[name]);
    await cdp.send("Emulation.setCPUThrottlingRate", { rate: cpu });
    const bytes = { document: 0, script: 0, other: 0 };
    p.on("requestfinished", async (r) => {
      const s = await r.sizes().catch(() => null);
      if (!s) return;
      const k = r.resourceType() === "document" ? "document" : r.resourceType() === "script" ? "script" : "other";
      bytes[k] += s.responseBodySize + s.responseHeadersSize;
    });
    await p.goto(BASE + "/", { waitUntil: "commit" });
    await p.waitForFunction(() => window.__marks?.hydrated, null, { timeout: 120_000, polling: 50 });
    await p.waitForLoadState("networkidle");
    const m = await p.evaluate(() => window.__marks);
    const nav = await p.evaluate(() => { const n = performance.getEntriesByType("navigation")[0]; return { ttfb: Math.round(n.responseStart), dcl: Math.round(n.domContentLoadedEventEnd) }; });
    const scripts = await p.evaluate(() => performance.getEntriesByType("resource").filter((e) => e.initiatorType === "script").length);
    rows.push({ net: name, cpu, run, ttfb: nav.ttfb, post: m.post, hydrated: m.hydrated, gap: m.hydrated - m.post, dcl: nav.dcl, htmlKB: +(bytes.document / 1024).toFixed(1), jsKB: +(bytes.script / 1024).toFixed(1), scripts });
    await c.close();
  }
}
console.table(rows);
await browser.close();
