// モーダルを通らずに描き直す道（JSON の読み込み）で、フォーカスと DOM の変化を見る
import { chromium } from "playwright";
import { writeFileSync } from "node:fs";
const APPS = [
  { name: "day13（素の JS）", url: "http://localhost:8013/", login: (p) => p.click("#loginBtn") },
  { name: "day24（React）", url: "http://localhost:8024/", login: async (p) => { await p.fill('input[aria-label="パスワード"]', "local-me-password"); await p.click("button:has-text('ログイン')"); } },
];
const browser = await chromium.launch();
for (const app of APPS) {
  const page = await browser.newPage();
  await page.route("http://127.0.0.1:54321/**", (r) => r.continue({ url: r.request().url().replace("127.0.0.1", "host.docker.internal") }));
  await page.goto(app.url);
  await app.login(page);
  await page.locator(".source-badge", { hasText: "Supabase" }).waitFor();
  await page.waitForTimeout(300);
  // 今の表示から101日分の JSON を作り、Day 5 の状態だけを変える
  const data = await page.evaluate(() => [...document.querySelectorAll(".day-cell")].map((c, i) => {
    const status = [...c.classList].find((x) => x.startsWith("status-")).slice(7);
    const m = c.title.match(/^Day \d+(?:: (.*))? - /);
    return { day: i + 1, title: m?.[1] ?? "", status, notes: "" };
  }));
  data[4].status = data[4].status === "done" ? "in_progress" : "done";
  writeFileSync("/tmp/import.json", JSON.stringify(data));
  await page.evaluate(() => {
    window.__d7 = document.querySelectorAll(".day-cell")[6];
    window.__d7.tabIndex = 0; window.__d7.focus();
    window.__m = { added: 0, removed: 0, attributes: 0, text: 0 };
    new MutationObserver((l) => { for (const m of l) { window.__m.added += m.addedNodes.length; window.__m.removed += m.removedNodes.length; if (m.type === "attributes") window.__m.attributes++; if (m.type === "characterData") window.__m.text++; } })
      .observe(document.getElementById("grid"), { subtree: true, childList: true, attributes: true, characterData: true });
  });
  const before = await page.evaluate(() => document.activeElement === window.__d7);
  await page.setInputFiles('input[type="file"]', "/tmp/import.json");
  await page.locator(".toast", { hasText: "インポートしました" }).waitFor();
  await page.waitForTimeout(300);
  const r = await page.evaluate(() => ({ ...window.__m, same: window.__d7.isConnected, focus: document.activeElement === window.__d7, active: document.activeElement.tagName + (document.activeElement.className ? "." + document.activeElement.className.split(" ")[0] : "") }));
  console.log(`== ${app.name}: JSON の読み込み（Day 5 だけ違う）`);
  console.log(`  #grid の変化: 追加 ${r.added}・削除 ${r.removed}・属性 ${r.attributes}・文字 ${r.text}`);
  console.log(`  Day 7: 要素は同じまま ${r.same}、フォーカス 前 ${before} → 後 ${r.focus}（activeElement: ${r.active}）`);
  await page.close();
}
await browser.close();
