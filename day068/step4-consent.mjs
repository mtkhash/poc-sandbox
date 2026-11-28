// day68 ステップ4: Go SDK のクライアントが渡す authorize の URL をブラウザで開き、alice でログインして「許可する」を押す。
// 戻り先（127.0.0.1 の Go の待ち受け）へ移るまで待つ。code は Go の待ち受けが受け取る。
//   node step4-consent.mjs <authorize の URL> <スクショの名前>
import { mkdirSync } from "node:fs";
import { chromium } from "playwright";

const [url, shot = "step4-consent"] = process.argv.slice(2);
const OUT = new URL("./out/", import.meta.url).pathname;
mkdirSync(OUT, { recursive: true });

const browser = await chromium.launch();
const page = await (await browser.newContext()).newPage();
try {
  await page.goto(url);
  if (new URL(page.url()).pathname === "/login") {
    await page.fill('input[name="name"]', "alice");
    await page.fill('input[name="password"]', "password-day67-alice");
    await page.click('button:has-text("ログイン")');
    await page.waitForURL(/\/oauth\/authorize\?/);
  }
  const allow = page.locator('button:has-text("許可する")');
  const err = page.locator("p.error");
  await Promise.race([allow.waitFor(), err.waitFor()]);
  await page.screenshot({ path: `${OUT}${shot}.png`, fullPage: true });
  if (await err.count()) {
    console.error("同意の画面ではなくエラー:", await err.innerText());
    process.exit(2);
  }
  console.error("同意の画面:", (await page.locator("div.card", { hasText: "使おうとしています" }).innerText()).replace(/\n+/g, " / "));
  await allow.click();
  await page.waitForURL(/^http:\/\/127\.0\.0\.1:33419\/callback/);
} finally {
  await browser.close();
}
