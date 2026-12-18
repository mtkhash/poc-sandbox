// day77 ステップ2: Kibana の APM のサービス一覧と Discover（traces-*）を開いて、画面の写しと見えた文字を出す
//   node kibana-shot.mjs <出力のディレクトリ>
import { chromium } from "playwright";

const KB = process.env.KB || "http://127.0.0.1:5677";
const out = process.argv[2] || ".";
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
for (const [name, url] of [
  ["apm", `${KB}/app/apm/services?rangeFrom=now-1h&rangeTo=now`],
  ["discover", `${KB}/app/discover#/?_g=(time:(from:now-1h,to:now))&_a=(dataSource:(type:esql),query:(esql:'FROM traces-* | STATS spans = COUNT(*) BY resource.attributes.service.name'))`],
]) {
  await page.goto(url);
  await page.waitForTimeout(12000);
  await page.screenshot({ path: `${out}/kibana-${name}.png` });
  const text = (await page.locator("main, [role=main], body").first().innerText()).replace(/\s+/g, " ").slice(0, 600);
  console.log(`--- ${name}: ${text}`);
}
await browser.close();
