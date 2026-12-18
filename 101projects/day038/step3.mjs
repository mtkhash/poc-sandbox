// ステップ3: 画面で 2 段階認証を有効にし、ログインの 2 段目を通す（本物のブラウザ）
import { chromium } from "playwright";
import { nextWindow, totp } from "./totp.mjs";

const WEB = "http://localhost:8100";
const name = "ui" + (Date.now() % 1000000);
const pw = `${name} rides the night ferry home`;
const browser = await chromium.launch();
const page = await (await browser.newContext()).newPage();
const say = (...a) => console.log(...a);

await page.goto(`${WEB}/register`);
await page.fill("input[name=name]", name);
await page.fill("input[name=displayName]", name);
await page.fill("input[name=password]", pw);
await page.click("button:has-text('登録する')");
await page.waitForURL(`${WEB}/`);

await page.goto(`${WEB}/settings`);
await page.fill("form:has-text('はじめる') input[name=password]", "wrong password here");
await page.click("button:has-text('はじめる')");
await page.waitForSelector(".error");
say("パスワード違い:", await page.textContent("form:has-text('はじめる') .error"));
await page.fill("form:has-text('はじめる') input[name=password]", pw);
await page.click("button:has-text('はじめる')");
await page.waitForSelector("svg");
const secret = await page.textContent("code");
say("秘密（手入力用）:", secret, " QR の svg:", await page.locator("form svg").count());
await page.locator("form svg").screenshot({ path: "qr.png" });

await page.fill("input[name=code]", "000000");
await page.click("button:has-text('有効にする')");
await page.waitForSelector(".error");
say("違うコード:", await page.textContent("form:has-text('有効にする') .error"));
await page.fill("input[name=code]", totp(secret));
await page.click("button:has-text('有効にする')");
await page.waitForSelector("pre");
const recovery = (await page.textContent("pre")).trim().split("\n");
say("回復コード:", recovery.length, "個");
await page.reload();
say("再読み込み後:", (await page.textContent("form:has-text('2 段階認証を外す') p")).trim());

// ログアウトして、ログインし直す
await page.goto(`${WEB}/`);
await page.click("button:has-text('ログアウト')");
await page.goto(`${WEB}/login`);
const login = async () => {
  await page.fill("input[name=name]", name);
  await page.fill("input[name=password]", pw);
  await page.click("button:has-text('ログイン')");
  await page.waitForSelector("input[name=code]");
};
await login();
say("パスワードの後:", page.url(), "| 2 段目のフォーム:", (await page.textContent("form p")).slice(0, 30));
await page.fill("input[name=code]", "123456");
await page.click("button:has-text('ログイン')");
await page.waitForSelector(".error");
say("違うコード:", await page.textContent(".error"), "|", page.url());
await nextWindow(); // 有効にした時の窓のコードは使えないので、次の窓まで待つ
await page.fill("input[name=code]", totp(secret));
await page.click("button:has-text('ログイン')");
await page.waitForURL(`${WEB}/`);
say("コードで入れた:", page.url());

// 回復コード
await page.click("button:has-text('ログアウト')");
await page.goto(`${WEB}/login`);
await login();
await page.fill("input[name=code]", recovery[0]);
await page.click("button:has-text('ログイン')");
await page.waitForURL(`${WEB}/`);
say("回復コードで入れた:", page.url());

// 外す
await page.goto(`${WEB}/settings`);
const off = page.locator("form:has-text('2 段階認証を外す')");
say("残りの回復コード:", (await off.locator("p").first().textContent()).trim());
await off.locator("input[name=password]").fill(pw);
await off.locator("input[name=code]").fill(recovery[1]);
await off.locator("button").click();
await page.waitForSelector("text=2 段階認証を外しました");
say("外した");
await browser.close();
