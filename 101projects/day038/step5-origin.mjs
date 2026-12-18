// ステップ5: Go が許すオリジンを変えて、署名の中のオリジンが合わない時に断るか確かめる（偽のサイトで作らせた署名の想定）
import { execSync } from "node:child_process";
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const name = "po" + (Date.now() % 1000000);
const pw = `${name} rides the night ferry home`;
const restartApi = (origins) =>
  execSync(`cd ../products/sns && WEBAUTHN_ORIGINS=${origins} docker compose up -d api >/dev/null 2>&1 && sleep 4`, { stdio: "inherit" });

const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
const cdp = await ctx.newCDPSession(page);
await cdp.send("WebAuthn.enable");
await cdp.send("WebAuthn.addVirtualAuthenticator", {
  options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
});
await page.goto(`${WEB}/register`);
await page.fill("input[name=name]", name);
await page.fill("input[name=displayName]", name);
await page.fill("input[name=password]", pw);
await page.click("button:has-text('登録する')");
await page.waitForURL(`${WEB}/`);
await page.goto(`${WEB}/settings`);
const add = page.locator("form:has-text('パスキーを登録する')");
await add.locator("input[name=password]").fill(pw);
await add.locator("button").click();
await page.waitForSelector("li.post");
console.log("登録した（許すオリジン http://localhost:8100）");

restartApi("http://evil.example:8100");
await page.goto(`${WEB}/login`);
await page.click("button:has-text('パスキーでログイン')");
await page.waitForSelector("span.error", { timeout: 8000 });
console.log("許すオリジンを http://evil.example:8100 にして、署名の中のオリジンが http://localhost:8100 の時:", (await page.textContent("span.error")).trim());

restartApi("http://localhost:8100");
await page.goto(`${WEB}/login`);
await page.click("button:has-text('パスキーでログイン')");
await page.waitForURL(`${WEB}/`, { timeout: 8000 });
console.log("戻すと入れる:", page.url());
await browser.close();
