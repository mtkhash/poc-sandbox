// ステップ6: Google でログインする人の 2 段階認証。偽の IdP（fake-idp.mjs）を使う。
//   node step6.mjs        … 今の動き（直す前は、Google でログインするとコードを聞かない）
import { chromium } from "playwright";
import { nextWindow, totp } from "./totp.mjs";

const WEB = "http://localhost:8100";
const API = "http://127.0.0.1:8101";
const IDP = "http://localhost:9100";
const run = Date.now() % 1000000;
const say = (...a) => console.log(...a);
const api = async (method, path, body, token) => {
  const r = await fetch(API + path, { method, headers: { "content-type": "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined });
  return { status: r.status, body: await r.json().catch(() => null) };
};
const as = (sub) => fetch(`${IDP}/_as?sub=${sub}`);

const browser = await chromium.launch();
const page = await (await browser.newContext()).newPage();
page.setDefaultTimeout(15000);
const logout = async () => { await page.goto(`${WEB}/`); await page.click("button:has-text('ログアウト')"); };

// ---- パスワードがある人に Google をつなぎ、TOTP を有効にする ----
const name = "gl" + run, pw = `${name} rides the night ferry home`, sub = "sub" + run;
await page.goto(`${WEB}/register`);
await page.fill("input[name=name]", name);
await page.fill("input[name=displayName]", name);
await page.fill("input[name=password]", pw);
await page.click("button:has-text('登録する')");
await page.waitForURL(`${WEB}/`);
await as(sub);
await page.goto(`${WEB}/settings`);
await page.click("a:has-text('Google をつなぐ')");
await page.waitForURL(/settings\?google=/);
say("Google をつないだ:", page.url().split("?")[1]);

const tok = (await api("POST", "/tokens", { name, password: pw })).body.accessToken;
const setup = (await api("POST", "/me/totp", { password: pw }, tok)).body;
const conf = await api("POST", "/me/totp/confirm", { code: totp(setup.secret) }, tok);
say("TOTP を有効にした:", conf.status);

// ---- Google でログイン ----
await logout();
const viaGoogle = async () => {
  await page.goto(`${WEB}/login`);
  await page.click("a:has-text('Google でログイン')");
  await page.waitForLoadState("networkidle");
};
await viaGoogle();
say("Google でログイン →", new URL(page.url()).pathname, "| コードを聞かれた:", (await page.locator("input[name=code]").count()) > 0);
if (new URL(page.url()).pathname === "/login/mfa") {
  await page.fill("input[name=code]", "123456");
  await page.click("button:has-text('ログイン')");
  await page.waitForSelector(".error");
  say("違うコード:", (await page.textContent(".error")).trim(), "|", new URL(page.url()).pathname);
  await nextWindow(); // 有効にした時の窓のコードは使えない
  await page.fill("input[name=code]", totp(setup.secret));
  await page.click("button:has-text('ログイン')");
  await page.waitForURL(`${WEB}/`);
  say("正しいコード →", new URL(page.url()).pathname, "| 名前が出る:", (await page.textContent("body")).includes(name));
}

// ---- Google だけで登録した人（パスワードがない） ----
const only = "only" + run;
await logout();
await as("only-sub-" + run);
await viaGoogle();
say("初めての Google →", new URL(page.url()).pathname);
await page.fill("input[name=name]", only);
await page.click("button[type=submit], form button");
await page.waitForURL(`${WEB}/`);
await page.goto(`${WEB}/settings`);
const f = page.locator("form:has-text('はじめる')");
await f.locator("input[name=password]").fill("anything at all here");
await f.locator("button").click();
await page.waitForSelector("p.error");
say("パスワードのない人が TOTP を始める:", (await page.textContent("form:has-text('はじめる') p.error")).trim());
const pk = page.locator("form:has-text('パスキーを登録する')");
await pk.locator("input[name=password]").fill("anything at all here");
await pk.locator("button").click();
await page.waitForSelector("p.error");
say("パスワードのない人がパスキーを登録:", (await page.locator("p.error").last().textContent()).trim());
await browser.close();
