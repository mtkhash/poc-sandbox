// ステップ5: いいね。遅い 3G で押してから ♥ の数が変わるまで、切った時、連打（node step5.mjs 前 / 後）
import { BASE, NET, STATE, launch, throttle } from "./lib.mjs";

const label = process.argv[2] ?? "";
const browser = await launch();
const heart = (p) => p.locator(".post-actions button").first();
async function ready(p) {
  await p.waitForFunction(() => { const b = document.querySelector(".post-actions button"); return b && Object.keys(b).some((k) => k.startsWith("__reactProps")); }, null, { timeout: 60_000 });
}
// 1 件目を「いいねしていない」にそろえる
async function reset(c) {
  const q = await c.newPage();
  await q.goto(BASE + "/");
  await ready(q);
  if ((await heart(q).getAttribute("aria-pressed")) === "true") { await heart(q).click(); await q.waitForFunction(() => document.querySelector(".post-actions button").getAttribute("aria-pressed") === "false"); }
  await q.close();
}
// 押した後、文字が変わった時刻・最後に落ち着いた値を、画面の中で記録する
const watch = () => {
  const b = document.querySelector(".post-actions button");
  window.__w = { start: performance.now(), changes: [] };
  let last = b.textContent + "|" + b.getAttribute("aria-pressed");
  new MutationObserver(() => {
    const now = document.querySelector(".post-actions button");
    const v = now.textContent + "|" + now.getAttribute("aria-pressed");
    if (v !== last) { window.__w.changes.push([Math.round(performance.now() - window.__w.start), v]); last = v; }
  }).observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
};

const rows = [];
for (const scene of ["ふつう", "ふつう", "ふつう", "切る(A)", "切る(B)", "2 回押す"]) {
  const c = await browser.newContext({ storageState: STATE });
  await reset(c);
  const p = await c.newPage();
  await throttle(p, NET.slow3g);
  await p.goto(BASE + "/");
  await ready(p);
  let bytes = 0;
  p.on("requestfinished", async (r) => { if (r.headers()["next-action"]) { const s = await r.sizes().catch(() => null); if (s) bytes += s.responseBodySize; } });
  if (scene.startsWith("切る")) {
    let once = true;
    await p.route("**/*", async (route) => {
      const r = route.request();
      if (!once || !r.headers()["next-action"]) return route.fallback();
      once = false;
      if (scene === "切る(A)") return route.abort("internetdisconnected");
      await route.fetch();
      return route.abort("connectionreset");
    });
  }
  const before = await heart(p).textContent();
  await p.evaluate(watch);
  await heart(p).click();
  if (scene === "2 回押す") { await p.waitForTimeout(150); await heart(p).click().catch(() => {}); }
  await p.waitForTimeout(6000);
  const w = await p.evaluate(() => window.__w);
  const errorPage = await p.locator("h1", { hasText: "いま表示できません" }).count();
  // DB の値（遅くしないページで読む）
  const q = await c.newPage();
  await q.goto(BASE + "/");
  const db = (await heart(q).textContent()) + "|" + (await heart(q).getAttribute("aria-pressed"));
  rows.push({ label, scene, before, firstChangeMs: w.changes[0]?.[0] ?? "-", changes: w.changes.map(([t, v]) => `${t}ms:${v}`).join(" → ").slice(0, 80), errorPage: !!errorPage, actionKB: +(bytes / 1024).toFixed(1), db });
  await c.close();
}
console.table(rows);
await browser.close();
