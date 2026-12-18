// day67 ステップ2: 画面のフォームで問い、要約の文字が画面に増えていく時刻を記録する（Playwright・Chromium）
// node day067/step2-ui.mjs   … out/step2-ui.png に終わった時の画面
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', "alice");
await page.fill('input[name="password"]', "password-day67-alice");
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);
await page.fill('input[name="question"]', "ラーメン屋について、みんな何て言ってる？");
// 要約の段落の文字数が変わるたびに、押してからの時刻を残す
await page.evaluate(() => {
  window.__t = [];
  new MutationObserver(() => {
    const p = document.querySelector("p.summary");
    const n = p ? p.textContent.length : 0;
    const last = window.__t.at(-1);
    if (!last || last[1] !== n) window.__t.push([Math.round(performance.now() - window.__t0), n]);
  }).observe(document.body, { subtree: true, childList: true, characterData: true });
});
await page.evaluate(() => (window.__t0 = performance.now()));
await page.click('button:has-text("AI に聞く")');
await page.waitForSelector("text=元にした投稿", { timeout: 30000 });
const t = await page.evaluate(() => window.__t);
console.log("変わった回数", t.length, "最初", t[0], "最後", t.at(-1));
console.log(t.map(([ms, n]) => `${ms}:${n}`).join(" "));
await page.screenshot({ path: new URL("./out/step2-ui.png", import.meta.url).pathname, fullPage: false });
await browser.close();
