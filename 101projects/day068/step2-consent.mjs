// day68 ステップ2: 同意の画面をブラウザで通す（Playwright）。
//   1. 未ログインで /oauth/authorize → どこへ回るか（状態コード・Location・預けた Cookie）
//   2. ログイン → 同意の画面へ戻るか → 許可 → 戻り先に code・state・iss
//   3. 拒否 → error=access_denied
//   4. 戻り先が登録と違う → 戻さずに画面で止まるか
// 戻り先（http://127.0.0.1:33418/callback）は誰も待っていないので、page.route で受けて URL を記録する。
// node day068/step2-consent.mjs   … out/step2-*.png に画面
import { mkdirSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const CB = "http://127.0.0.1:33418/callback";
const OUT = new URL("./out/", import.meta.url).pathname;
mkdirSync(OUT, { recursive: true });

const reg = await (await fetch(`${WEB}/oauth/register`, {
  method: "POST", headers: { "content-type": "application/json" },
  body: JSON.stringify({ client_name: "Playwright の試し", redirect_uris: [CB], application_type: "native" }),
})).json();
const verifier = randomBytes(32).toString("base64url");
const challenge = createHash("sha256").update(verifier).digest("base64url");
const authorize = (over = {}) => `${WEB}/oauth/authorize?` + new URLSearchParams({
  client_id: reg.client_id, redirect_uri: CB, response_type: "code", code_challenge: challenge, code_challenge_method: "S256",
  resource: "http://127.0.0.1:8104", scope: "read", state: "st-pw", ...over,
});

// 1. 未ログイン（リダイレクトを追わずに 1 回だけ）
const r1 = await fetch(authorize(), { redirect: "manual" });
console.log("1. 未ログイン:", r1.status, "Location:", r1.headers.get("location"), "Set-Cookie:", (r1.headers.get("set-cookie") ?? "").replace(/oauth_return=[^;]{40}[^;]*/, (m) => m.slice(0, 60) + "…"));

const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
const landed = [];
await ctx.route(`${CB}**`, (route) => { landed.push(route.request().url()); route.fulfill({ status: 200, body: "callback" }); });

await page.goto(authorize());
console.log("   ブラウザで開いた後の URL:", page.url());
await page.fill('input[name="name"]', "alice");
await page.fill('input[name="password"]', "password-day67-alice");
await page.click('button:has-text("ログイン")');
await page.waitForURL(/\/oauth\/authorize\?/);
await page.waitForSelector('button:has-text("許可する")');
console.log("2. ログインの後の URL:", page.url().slice(0, 80) + "…");
console.log("   画面の文:", (await page.locator("div.card", { hasText: "使おうとしています" }).innerText()).replace(/\n+/g, " / "));
await page.screenshot({ path: `${OUT}step2-consent.png`, fullPage: true });
await page.click('button:has-text("許可する")');
await page.waitForURL(`${CB}**`);
const u = new URL(landed.at(-1));
console.log("   許可 → 戻り先:", u.origin + u.pathname, "code:", u.searchParams.get("code")?.slice(0, 8) + "…", "state:", u.searchParams.get("state"), "iss:", u.searchParams.get("iss"));

// code を token に替えられるか（ブラウザで通した code）
const tok = await (await fetch(`${WEB}/oauth/token`, {
  method: "POST", headers: { "content-type": "application/x-www-form-urlencoded" },
  body: new URLSearchParams({ grant_type: "authorization_code", code: u.searchParams.get("code"), code_verifier: verifier, redirect_uri: CB, client_id: reg.client_id, resource: "http://127.0.0.1:8104" }),
})).json();
console.log("   token:", tok.token_type, tok.expires_in, tok.scope, "refresh:", !!tok.refresh_token);

// 3. 拒否
await page.goto(authorize({ state: "st-deny" }));
await page.click('button:has-text("拒否する")');
await page.waitForURL(`${CB}**`);
const d = new URL(landed.at(-1));
console.log("3. 拒否 → 戻り先:", Object.fromEntries(d.searchParams));

// 4. 戻り先が登録と違う
const before = landed.length;
await page.goto(authorize({ redirect_uri: "https://evil.example/callback" }));
await page.waitForSelector("p.error");
console.log("4. 戻り先が違う:", page.url().startsWith(WEB) ? "画面に残った" : "移った: " + page.url(), "/", await page.locator("p.error").innerText(), "/ 戻り先への移動:", landed.length - before);
await page.screenshot({ path: `${OUT}step2-bad-redirect.png`, fullPage: true });

// 5. scope がおかしい（戻り先は確か）→ error を付けて戻す
await page.goto(authorize({ scope: "admin", state: "st-scope" }));
await page.waitForURL(`${CB}**`);
console.log("5. scope=admin → 戻り先:", Object.fromEntries(new URL(landed.at(-1)).searchParams));
await browser.close();
