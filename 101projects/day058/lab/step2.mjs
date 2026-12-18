// day58 ステップ2: 画面から投稿し、Server Action の refresh() で作り直された画面に、その投稿があるかを数える。
// フォームが空に戻った（state.ok）時点で、新しい画面はもう当たっている（同じ遷移で返る）。なければ、読み直すまで古いまま
//   node step2.mjs [回数] [名前]
import { chromium } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const n = Number(process.argv[2] || 50);
const name = process.argv[3] || "load0001";
const label = process.env.LABEL || "";
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', name);
await page.fill('input[name="password"]', "load-password-day57-xyz");
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);

let stale = 0;
const took = [];
for (let i = 0; i < n; i++) {
  const body = `day58 step2 web ${i} ${Date.now()}`;
  await page.fill('textarea[name="body"]', body);
  const t0 = Date.now();
  await page.click('button:has-text("投稿する")');
  await page.waitForFunction(() => document.querySelector('textarea[name="body"]').value === "");
  took.push(Date.now() - t0);
  const first = await page.locator("li.post .post-body").first().textContent();
  if (first !== body) stale++;
  await page.goto(`${WEB}/`); // 次の回のために読み直す（古いままの画面から始めない）
}
await browser.close();
took.sort((a, b) => a - b);
console.log(`${label} n=${n} 見えない=${stale} (${((100 * stale) / n).toFixed(1)}%) 投稿〜画面 p50=${took[n >> 1]}ms`);
