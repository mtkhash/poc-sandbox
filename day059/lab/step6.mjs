// day59 ステップ6: 本文の上限・Cookie を画面で確かめる（Playwright）
//   node step6.mjs body <ラベル> [バイト数]   投稿のフォームから大きな本文を送り、Server Action の応答と画面の文言を出す
//   node step6.mjs cookie <ラベル>            chromium・firefox・webkit でログインし、Cookie を受け取ったか・/ が見えるかを出す
import { chromium, firefox, webkit } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const [mode, label = "run", sizeArg = "20480"] = process.argv.slice(2);
const out = (o) => console.log(JSON.stringify({ label, ...o }));

async function login(browserType) {
  const browser = await browserType.launch();
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  const setCookies = [];
  page.on("response", async (r) => {
    const h = await r.headersArray().catch(() => []);
    for (const x of h) if (x.name.toLowerCase() === "set-cookie") setCookies.push(...x.value.split("\n").map((v) => v.split(";").map((s) => s.trim()).filter((s) => !/^(sid|bff|__Host-sid|__Host-bff|device|__Secure-sid)=/.test(s) || true).join("; ").replace(/=([^;]{8})[^;]*/, "=$1…")));
  });
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', "load0001");
  await page.fill('input[name="password"]', "load-password-day57-xyz");
  await page.click('button:has-text("ログイン")');
  let ok = true;
  try { await page.waitForURL(`${WEB}/`, { timeout: 8000 }); } catch { ok = false; }
  // / を開き直して、ログインした画面（投稿のフォーム）が出るか
  await page.goto(`${WEB}/`);
  const seesHome = page.url() === `${WEB}/` && (await page.locator('textarea[name="body"]').count()) > 0;
  const cookies = (await ctx.cookies()).map((c) => ({ name: c.name, secure: c.secure, httpOnly: c.httpOnly, sameSite: c.sameSite, path: c.path, domain: c.domain }));
  return { browser, ctx, page, ok, seesHome, cookies, setCookies };
}

if (mode === "cookie") {
  for (const [name, t] of [["chromium", chromium], ["firefox", firefox], ["webkit", webkit]]) {
    try {
      const r = await login(t);
      out({ kind: "cookie", browser: name, loginRedirected: r.ok, seesHome: r.seesHome, url: r.page.url(), cookies: r.cookies, setCookie: r.setCookies.filter((s) => /sid|bff/.test(s)) });
      await r.browser.close();
    } catch (e) {
      out({ kind: "cookie", browser: name, error: String(e).slice(0, 200) });
    }
  }
} else {
  const size = Number(sizeArg);
  const r = await login(chromium);
  const { page } = r;
  const actions = [];
  page.on("response", async (res) => {
    const req = res.request();
    if (req.method() !== "POST") return;
    const body = await res.text().catch(() => "");
    actions.push({ status: res.status(), ct: res.headers()["content-type"], server: res.headers()["server"], len: body.length, head: body.slice(0, 160).replace(/\s+/g, " "), ms: Math.round(res.request().timing().responseEnd) });
  });
  // ブラウザの maxLength（280文字）は打つ時の親切なので外し、大きな本文を入れる
  await page.evaluate(() => document.querySelector('textarea[name="body"]').removeAttribute("maxlength"));
  await page.fill('textarea[name="body"]', "あ".repeat(Math.floor(size / 3)) + "a".repeat(size % 3));
  const t0 = Date.now();
  await page.click('button:has-text("投稿する")');
  await page.waitForTimeout(3000);
  const errorText = await page.locator("form.card p.error, form.card small.error").allTextContents();
  const h1 = await page.locator("h1").allTextContents();
  const bodyText = (await page.locator("body").innerText()).slice(0, 200).replace(/\s+/g, " ");
  out({ kind: "body", size, loggedIn: r.seesHome, ms: Date.now() - t0, actions, formError: errorText, h1, bodyText });
  await r.browser.close();
}
