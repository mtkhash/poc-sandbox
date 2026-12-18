// day59 ステップ3: 画面から load0021〜0070 でログインし、BFF の Cookie を1行に1人ずつ出す（SSE を BFF 経由で張るため）
//   node cookies3.mjs > cookies3.txt
import { chromium } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const browser = await chromium.launch();
for (let i = 21; i <= 70; i++) {
  const name = `load${String(i).padStart(4, "0")}`;
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', "load-password-day57-xyz");
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  const c = await ctx.cookies();
  process.stdout.write(`${name}\t${c.map((x) => `${x.name}=${x.value}`).join("; ")}\n`);
  await ctx.close();
}
await browser.close();
