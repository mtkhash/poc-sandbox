// day68 ステップ5: 手元のホスト（step5-host/host.mjs）を開き、iframe に描かれたタイムラインのスクショを撮り、画面のボタンから get_profile を呼ぶ。
//   node day068/step5-app.mjs
import { chromium } from "playwright";

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 900, height: 900 } });
await page.goto("http://127.0.0.1:8130/");
const frame = page.frameLocator("iframe");
await frame.locator(".post").first().waitFor({ timeout: 15000 });
const sandbox = await page.locator("iframe").getAttribute("sandbox");
const status = await frame.locator("#status").textContent();
const probe = await frame.locator("#probe").textContent();
await frame.locator("button").first().click();
await frame.locator(".profile").first().waitFor({ timeout: 10000 });
const profile = await frame.locator(".profile").first().textContent();
// 親から iframe の中を覗けるか（逆向き）
const parentReads = await page.evaluate(() => { try { return String(document.querySelector("iframe").contentDocument); } catch (e) { return e.name; } });
const hostCookie = await page.evaluate(() => document.cookie);
const log = await page.locator("#log li").allTextContents();
await page.screenshot({ path: new URL("./out/step5-app.png", import.meta.url).pathname, fullPage: true });
console.log(JSON.stringify({ sandbox, status, probe, profile, parentReads, hostCookie, log }, null, 1));
await browser.close();
