// ステップ5: パスキー。Chromium の仮想の認証器（CDP の WebAuthn）で、登録・パスワードなしのログイン・複製の検出・削除を通す
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const name = "pk" + (Date.now() % 1000000);
const pw = `${name} rides the night ferry home`;
const say = (...a) => console.log(...a);
const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
const cdp = await ctx.newCDPSession(page);
await cdp.send("WebAuthn.enable");
const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
  options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
});
const creds = async () => (await cdp.send("WebAuthn.getCredentials", { authenticatorId })).credentials;

await page.goto(`${WEB}/register`);
await page.fill("input[name=name]", name);
await page.fill("input[name=displayName]", name);
await page.fill("input[name=password]", pw);
await page.click("button:has-text('登録する')");
await page.waitForURL(`${WEB}/`);

// 登録
await page.goto(`${WEB}/settings`);
const add = page.locator("form:has-text('パスキーを登録する')");
await add.locator("input[name=password]").fill("wrong password here");
await add.locator("button").click();
await page.waitForSelector("p.error:has-text('パスワードが違います')");
say("パスワード違い:", await page.textContent("p.error"));
await add.locator("input[name=name]").fill("仮想の端末");
await add.locator("input[name=password]").fill(pw);
await add.locator("button").click();
await page.waitForSelector("li.post:has-text('仮想の端末')");
let c = await creds();
say("登録できた。端末の資格情報:", c.length, "個、resident:", c[0].isResidentCredential, "、signCount:", c[0].signCount, "、userHandle の長さ:", Buffer.from(c[0].userHandle, "base64").length);

// ログアウト → パスキーでログイン（名前もパスワードも入れない）
const loginWithPasskey = async () => {
  await page.goto(`${WEB}/login`);
  await page.click("button:has-text('パスキーでログイン')");
  await Promise.race([page.waitForURL(`${WEB}/`, { timeout: 8000 }), page.waitForSelector("span.error", { timeout: 8000 })]).catch(() => {});
};
await page.goto(`${WEB}/`);
await page.click("button:has-text('ログアウト')");
await loginWithPasskey();
say("パスキーでログイン:", page.url(), "| 画面に名前:", (await page.textContent("body")).includes(name));
c = await creds();
say("ログイン後の signCount:", c[0].signCount);
await page.goto(`${WEB}/settings`);
say("一覧の「最後に使った」:", (await page.textContent("li.post .muted")).trim());

// 複製の検出: 端末の資格情報を、古い signCount に戻した複製に差し替える
const cur = (await creds())[0];
await cdp.send("WebAuthn.removeCredential", { authenticatorId, credentialId: cur.credentialId });
await cdp.send("WebAuthn.addCredential", { authenticatorId, credential: { ...cur, signCount: 0 } });
await page.goto(`${WEB}/`);
await page.click("button:has-text('ログアウト')");
await loginWithPasskey();
say("複製（signCount を 0 に戻した）でログイン:", page.url(), "|", (await page.locator("span.error").textContent().catch(() => "")) || "(エラー表示なし)");

// 本人確認なしの端末では登録できない（userVerification: required）
const nouv = await cdp.send("WebAuthn.addVirtualAuthenticator", {
  options: { protocol: "ctap2", transport: "usb", hasResidentKey: true, hasUserVerification: false, automaticPresenceSimulation: true },
});
await cdp.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
// ログインし直す（パスワード）
await page.goto(`${WEB}/login`);
await page.fill("input[name=name]", name);
await page.fill("input[name=password]", pw);
await page.click("button:has-text('ログイン')");
await page.waitForURL(`${WEB}/`);
await page.goto(`${WEB}/settings`);
const add2 = page.locator("form:has-text('パスキーを登録する')");
await add2.locator("input[name=password]").fill(pw);
await add2.locator("button").click();
await page.waitForSelector("p.error", { timeout: 10000 });
say("本人確認のできない認証器で登録:", await page.textContent("p.error"), "| 端末の資格情報:", (await cdp.send("WebAuthn.getCredentials", { authenticatorId: nouv.authenticatorId })).credentials.length);
await browser.close();
