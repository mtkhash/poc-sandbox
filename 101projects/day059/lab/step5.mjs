// day59 ステップ5: CSP の効き目を画面で確かめる（Playwright）。CSP_MODE を替えた web に対して1回ずつ動かす
//   node step5.mjs <ラベル>   → 1行ずつ JSON（ページごと・ログイン）を標準出力に出す
// 数えるもの: securitypolicyviolation（Report-Only の報告も入る）・コンソールの CSP の文言・XSS が動いたか（window.__xss）・
// ハイドレーションされたか（DOM に React の印 __reactFiber があるか）・クライアントでの移動（全体を読み直さずに移ったか）・SSE を開いたか・いいね
import { chromium } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const label = process.argv[2] || "run";
const out = (o) => console.log(JSON.stringify({ label, ...o }));
const browser = await chromium.launch();

async function newPage(ctx) {
  const page = await ctx.newPage();
  await page.addInitScript(() => {
    window.__v = [];
    document.addEventListener("securitypolicyviolation", (e) =>
      window.__v.push({ d: e.effectiveDirective, b: e.blockedURI, s: (e.sample || "").slice(0, 40), disp: e.disposition }));
  });
  const con = [];
  page.on("console", (m) => { if (/Content.Security.Policy/i.test(m.text())) con.push(m.text().slice(0, 160)); });
  const reqs = [];
  page.on("request", (r) => reqs.push(r.url()));
  return { page, con, reqs };
}

async function login(js) {
  const ctx = await browser.newContext({ javaScriptEnabled: js });
  const { page, con } = await newPage(ctx);
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', "load0001");
  await page.fill('input[name="password"]', "load-password-day57-xyz");
  await page.click('button:has-text("ログイン")');
  let ok = true;
  try { await page.waitForURL(`${WEB}/`, { timeout: 8000 }); } catch { ok = false; }
  const cookies = (await ctx.cookies()).map((c) => c.name);
  out({ kind: "login", js, ok, url: page.url(), cookies, console: con.length });
  // 開いたままだと、このタブが知らせの代表の鍵（Web Locks。day56）を持ち、ほかのタブは SSE を開かない
  await page.close();
  return ctx;
}

async function check(ctx, path) {
  const { page, con, reqs } = await newPage(ctx);
  await page.goto(`${WEB}${path}`, { waitUntil: "load" });
  await page.waitForTimeout(1500);
  const r = await page.evaluate(() => {
    const el = document.querySelector("main") || document.body;
    return {
      hydrated: Object.keys(el).some((k) => k.startsWith("__react")),
      nextF: typeof self.__next_f !== "undefined",
      xss: window.__xss === 1,
      v: window.__v,
    };
  });
  const sse = reqs.some((u) => u.includes("/api/events"));
  const byDir = {};
  for (const v of r.v) byDir[`${v.disp}:${v.d}:${v.b}`] = (byDir[`${v.disp}:${v.d}:${v.b}`] || 0) + 1;
  // 流した中身（Suspense の中）は、隠した div に届き、インラインのスクリプト（$RC）で差し替わる。止められると見えないまま
  const visiblePosts = await page.locator(".post:visible").count();
  const o = { kind: "page", path, visiblePosts, hydrated: r.hydrated, nextF: r.nextF, xss: r.xss, sse, violations: r.v.length, byDir, console: con.length };
  if (path === "/" && r.hydrated) {
    // クライアントでの移動: 印を置いてリンクを押し、印が残っていれば読み直していない
    await page.evaluate(() => { window.__m = 1; });
    await page.click('nav a[href="/u/load0001"]');
    await page.waitForURL(`${WEB}/u/load0001`, { timeout: 8000 }).catch(() => {});
    o.softNav = await page.evaluate(() => window.__m === 1);
    await page.goto(`${WEB}/`, { waitUntil: "load" });
    await page.waitForTimeout(800);
    // いいね: 先頭の投稿の ♥ を押し、数が変わるか。読み直しで変わったのか（JS なし相当）も印で見る
    try {
      const btn = page.locator(".post-actions button").first();
      const before = (await btn.textContent({ timeout: 5000 }))?.trim();
      await page.evaluate(() => { window.__m = 1; });
      await btn.click({ timeout: 5000 });
      await page.waitForTimeout(1500);
      o.like = { before, after: (await page.locator(".post-actions button").first().textContent({ timeout: 5000 }))?.trim(), reloaded: await page.evaluate(() => window.__m !== 1) };
    } catch (e) {
      o.like = { error: String(e.message).split("\n")[0], posts: await page.locator(".post").count(), text: (await page.locator("main").innerText()).slice(0, 120) };
    }
  }
  out(o);
  await page.close();
}

await (await login(false)).close();
const ctx = await login(true);
for (const p of ["/", "/login", "/register", "/settings", "/requests", "/reset", "/u/load0001"]) {
  // /login・/register はログインしていない人の画面なので、Cookie なしで見る
  if (p === "/login" || p === "/register" || p === "/reset") {
    const anon = await browser.newContext();
    await check(anon, p);
    await anon.close();
  } else await check(ctx, p);
}
await browser.close();
