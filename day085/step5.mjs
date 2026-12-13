// ステップ5: 送信中の止め（guard）の有無で、Enter 3 回の投稿の数と Server Action の POST の数、
// 投稿・失敗の後のフォーカスと、role=status・alert の中身（入れ物が前からあった同じ節か）を見る
import { BASE, STATE, launch } from "./lib.mjs";

const browser = await launch();
async function run(query) {
  const ctx = await browser.newContext({ storageState: STATE, viewport: { width: 1280, height: 900 } });
  const page = await ctx.newPage();
  // Server Action の POST（next-action の見出し）を 1.5 秒遅らせ、数える
  let actions = 0;
  await page.route("**/*", async (route) => {
    const r = route.request();
    if (r.method() === "POST" && r.headers()["next-action"]) {
      actions++;
      await new Promise((res) => setTimeout(res, 1500));
    }
    await route.continue();
  });
  await page.goto(`${BASE}/${query}`, { waitUntil: "networkidle" });
  // 知らせの入れ物に印を付け、後で同じ節かを見る
  await page.evaluate(() => { for (const e of document.querySelectorAll('[role="status"],[role="alert"]')) e.dataset.mark = "before"; });
  const text = `Enter 3 回 ${query || "guard"} ${Date.now()}`;
  await page.fill('textarea[name="body"]', text);
  await page.focus('button:has-text("投稿する")');
  const t0 = Date.now();
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  const during = await page.evaluate(() => ({ active: document.activeElement?.textContent, ariaDisabled: document.activeElement?.getAttribute("aria-disabled") }));
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  await page.keyboard.press("Enter");
  await page.locator(".post-body", { hasText: text }).first().waitFor({ timeout: 20000 });
  await page.waitForTimeout(6000); // 順番待ちの分が終わるまで
  const after = await page.evaluate(() => ({
    active: `${document.activeElement?.tagName} ${document.activeElement?.textContent}`,
    status: [...document.querySelectorAll('form [role="status"]')].map((e) => `${e.textContent}（${e.dataset.mark ?? "新しい節"}）`),
    alert: [...document.querySelectorAll('form [role="alert"]')].map((e) => `${e.textContent}（${e.dataset.mark ?? "新しい節"}）`),
  }));
  const shown = await page.locator(".post-body", { hasText: text }).count();
  await page.reload({ waitUntil: "networkidle" });
  const stored = await page.locator(".post-body", { hasText: text }).count();
  console.log([query || "guard", `POST ${actions}`, `画面 ${shown}`, `読み直し ${stored}`, `送信中のフォーカス ${during.active} aria-disabled=${during.ariaDisabled}`, `後のフォーカス ${after.active}`, `status ${JSON.stringify(after.status)}`, `alert ${JSON.stringify(after.alert)}`, `${Date.now() - t0}ms`].join("\t"));
  await ctx.close();
}
await run("?lab-noguard");
await run("");

// ログインの失敗: ボタンを Enter で押す（ステップ3は欄で Enter）
const ctx = await browser.newContext();
const p = await ctx.newPage();
await p.goto(`${BASE}/login`, { waitUntil: "networkidle" });
await p.evaluate(() => { for (const e of document.querySelectorAll('[role="alert"]')) e.dataset.mark = "before"; });
await p.fill('input[name="name"]', "d85a");
await p.fill('input[name="password"]', "違うパスワード違うパスワード");
await p.focus('button:has-text("ログイン")');
await p.keyboard.press("Enter");
await p.locator('[role="alert"]:not(:empty)').waitFor();
await p.waitForTimeout(500);
console.log("login", await p.evaluate(() => ({ active: `${document.activeElement?.tagName} ${document.activeElement?.textContent}`, alert: [...document.querySelectorAll('[role="alert"]')].map((e) => `${e.textContent}（${e.dataset.mark ?? "新しい節"}）`) })));
await browser.close();
