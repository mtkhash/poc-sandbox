// db を戻した後、未ログインのプロフィールがいつ戻るかを3秒ごとに見る。 node probe-a.mjs
import { chromium } from "playwright";
const b = await chromium.launch(); const t0 = Date.now();
for (let i = 0; i < 200; i++) {
  const p = await b.newPage();
  await p.goto("http://localhost:8100/u/spof64a");
  await p.waitForFunction(() => !document.body.innerText.includes("読み込んでいます")).catch(() => {});
  const t = await p.locator("main").innerText();
  console.log(((Date.now() - t0) / 1000).toFixed(0) + "s", t.includes("いま表示できません") ? "NG" : "OK");
  await p.close();
  if (!t.includes("いま表示できません")) break;
  await new Promise((ok) => setTimeout(ok, 3000));
}
await b.close();
