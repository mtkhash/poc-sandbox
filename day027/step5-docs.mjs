// day27 ステップ5: 外向けのドキュメント（Go が出す Redoc のページ）を開き、載っている操作と、載っていてはいけないものを確かめる
// docker run --rm -v "$PWD/day027":/pw -v "$OUT":/out -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step5-docs.mjs'
import { chromium } from "playwright";
const GO = "http://host.docker.internal:8101";
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
for (const v of ["v1", "v2"]) {
  await page.goto(`${GO}/docs/${v}`);
  await page.locator("[data-section-id^='operation/']").first().waitFor({ timeout: 30000 });
  const ops = await page.locator("[data-section-id^='operation/']").evaluateAll((els) => els.map((e) => e.getAttribute("data-section-id").replace("operation/", "")));
  const text = await page.locator("body").innerText();
  console.log(`${v}: 操作 ${ops.length} 個`, ops.join(","));
  console.log(`  非推奨の印: ${(text.match(/Deprecated/g) ?? []).length} 個`, "・429 の説明:", text.includes("回数の上限を超えた"));
  console.log("  載っていてはいけないもの:", ["/parts", "/tokens", "api-keys", "bearerJWT", "refreshToken", "password"].filter((w) => text.includes(w)));
  await page.screenshot({ path: `/out/docs-${v}.png` });
}
await page.goto(`${GO}/docs/v1-to-v2`);
await page.screenshot({ path: "/out/docs-v1-to-v2.png", fullPage: true });
await browser.close();
