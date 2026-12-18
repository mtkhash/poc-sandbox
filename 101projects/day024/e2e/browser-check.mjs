// day24 ステップ2: React 化したトラッカーを、ブラウザで確かめる
import { chromium } from "playwright";

const APP = "http://host.docker.internal:5174/";
const browser = await chromium.launch();

async function newPage() {
  const page = await browser.newPage();
  // アプリは Supabase を http://127.0.0.1:54321 と書いている。コンテナの中ではホストに届かないので宛先を書き換える
  await page.route("http://127.0.0.1:54321/**", (r) => r.continue({ url: r.request().url().replace("127.0.0.1", "host.docker.internal") }));
  page.on("dialog", (d) => { console.log("  ダイアログが出た:", d.message()); d.dismiss(); });
  page.on("pageerror", (e) => console.log("  ページのエラー:", e.message));
  return page;
}
const badge = (p) => p.locator(".source-badge").textContent();
const stat = (p, label) => p.locator(".stat-card", { hasText: label }).locator(".value").textContent();
const cell = (p, day) => p.locator(".day-cell").nth(day - 1);
async function login(p, who) {
  await p.fill('input[aria-label="メール"]', `${who}@example.test`);
  await p.fill('input[aria-label="パスワード"]', `local-${who}-password`);
  await p.click("button:has-text('ログイン')");
  await p.locator(".auth", { hasText: "ログイン中" }).waitFor();
  await p.locator(".source-badge", { hasText: "Supabase" }).waitFor();
}

const page = await newPage();
await page.goto(APP);
await page.locator(".day-cell").first().waitFor();
console.log("== ログインしていない");
console.log("  マスの数:", await page.locator(".day-cell").count(), "/ 表示:", await badge(page));
await cell(page, 3).click();
console.log("  マスを押す →", await page.locator(".toast").textContent(), "/ モーダル:", await page.locator("#editModal").count());

console.log("== me でログイン");
await login(page, "me");
console.log("  表示:", await badge(page), "/ 完了:", await stat(page, "完了"), "/ 進行中:", await stat(page, "進行中"));

console.log("== Day 10 を、XSS を仕込んだ内容で保存");
const xss = `<img src=x onerror="window.__xss=1">"'&`;
await cell(page, 10).click();
await page.fill("#titleInput", xss);
await page.selectOption("#statusSelect", "done");
await page.fill("#notesInput", "  前後の空白は消える  ");
await page.click("button:has-text('保存')");
await page.locator("#editModal").waitFor({ state: "detached" });
console.log("  Day 10 の class:", await cell(page, 10).getAttribute("class"));
console.log("  Day 10 の title 属性:", await cell(page, 10).getAttribute("title"));
console.log("  img の要素ができたか:", await page.locator(".day-cell img").count(), "/ onerror が動いたか:", await page.evaluate(() => window.__xss ?? "動いていない"));
console.log("  完了:", await stat(page, "完了"));

console.log("== キャンセルとモーダルの外");
await cell(page, 11).click();
await page.fill("#titleInput", "保存しない");
await page.click("button:has-text('キャンセル')");
console.log("  キャンセル後の Day 11 の title:", await cell(page, 11).getAttribute("title"));
await cell(page, 11).click();
console.log("  開き直した入力欄（前の入力が残らないか）:", JSON.stringify(await page.inputValue("#titleInput")));
await page.mouse.click(5, 5);
console.log("  外を押した後のモーダル:", await page.locator("#editModal").count());

console.log("== 読み込み直す（DB に残ったか）");
await page.reload();
await page.locator(".source-badge", { hasText: "Supabase" }).waitFor();
console.log("  Day 10 の title 属性:", await cell(page, 10).getAttribute("title"), "/ class:", await cell(page, 10).getAttribute("class"));

console.log("== ログアウト → other でログイン（RLS）");
await page.click("button:has-text('ログアウト')");
await page.locator(".source-badge", { hasText: "サンプル" }).waitFor();
console.log("  ログアウト後:", await badge(page));
await login(page, "other");
console.log("  other の表示:", await badge(page), "/ 完了:", await stat(page, "完了"), "/ Day 10:", await cell(page, 10).getAttribute("class"));

await browser.close();
