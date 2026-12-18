import { chromium } from "playwright";
const V = [["memo あり・onOpen は useCallback（今の形）", 8101], ["memo なし", 8102], ["memo あり・onOpen を毎回新しい関数に", 8103]];
const browser = await chromium.launch();
for (const [name, port] of V) {
  const page = await browser.newPage();
  await page.route("http://127.0.0.1:54321/**", (r) => r.continue({ url: r.request().url().replace("127.0.0.1", "host.docker.internal") }));
  await page.goto(`http://localhost:${port}/`);
  await page.fill('input[aria-label="パスワード"]', "local-me-password");
  await page.click("button:has-text('ログイン')");
  await page.locator(".source-badge", { hasText: "Supabase" }).waitFor();
  await page.waitForTimeout(300);
  const count = async (label, fn) => {
    await page.evaluate(() => { window.__renders = 0; });
    await fn();
    await page.waitForTimeout(300);
    return `${label} ${await page.evaluate(() => window.__renders)}`;
  };
  const out = [];
  out.push(await count("モーダルを開く", () => page.locator(".day-cell").nth(4).click()));
  const cur = await page.inputValue("#statusSelect");
  await page.selectOption("#statusSelect", cur === "done" ? "in_progress" : "done");
  out.push(await count("保存して閉じる", async () => { await page.click("button:has-text('保存')"); await page.locator("#editModal").waitFor({ state: "detached" }); }));
  out.push(await count("Markdown をコピー（トーストが出る）", () => page.click("button:has-text('Markdown')")));
  console.log(`${name}: DayCell の描画 → ${out.join(" / ")}`);
  await page.close();
}
await browser.close();
