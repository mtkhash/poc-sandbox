// day85 の共通の道具。利用者を作る・ログインの Cookie を保存する・axe を走らせる
import { chromium } from "playwright";
import { AxeBuilder } from "@axe-core/playwright";

export const BASE = "http://localhost:8100";
export const STATE = new URL("./.state.json", import.meta.url).pathname; // ログインの Cookie（コミットしない）
export const PASSWORD = "day85 のアクセシビリティを試すためのパスワード";

export const launch = (opts = {}) => chromium.launch(opts);

// 利用者を作る（いれば、ログインし直す）。Cookie を STATE に保存する
export async function ensureUser(browser, name) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${BASE}/register`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="displayName"]', name);
  await page.fill('input[name="password"]', PASSWORD);
  await page.click('button:has-text("登録する")');
  await page.waitForLoadState("networkidle");
  if (page.url().includes("/register")) {
    await page.goto(`${BASE}/login`);
    await page.fill('input[name="name"]', name);
    await page.fill('input[name="password"]', PASSWORD);
    await page.click('button:has-text("ログイン")');
    await page.waitForURL(`${BASE}/`);
  }
  await ctx.storageState({ path: STATE });
  return { ctx, page };
}

// WCAG 2.0〜2.2 の A・AA と、おすすめ（best-practice）の規則で検査する
export async function axe(page) {
  const r = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"])
    .analyze();
  const pick = (xs) => xs.map((v) => ({ id: v.id, impact: v.impact, tags: v.tags.filter((t) => /^wcag\d|best/.test(t)).join(" "), nodes: v.nodes.map((n) => n.target.join(" ")) }));
  return { violations: pick(r.violations), incomplete: pick(r.incomplete), passes: r.passes.length };
}
