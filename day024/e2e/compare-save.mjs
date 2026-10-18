// day24 ステップ3: day13（素の JS・innerHTML）と day24（React）で、Day 5 を1つ保存した時に何が起きるかを数える
// 2つとも同じコンテナの python の http.server が配る（day13 の写し: 8013、React のビルド: 8024）
import { chromium } from "playwright";

const APPS = [
  { name: "day13（素の JS）", url: "http://localhost:8013/", login: async (p) => p.click("#loginBtn") },
  {
    name: "day24（React）", url: "http://localhost:8024/", login: async (p) => {
      await p.fill('input[aria-label="パスワード"]', "local-me-password");
      await p.click("button:has-text('ログイン')");
    },
  },
];

const browser = await chromium.launch();
for (const app of APPS) {
  const page = await browser.newPage();
  await page.route("http://127.0.0.1:54321/**", (r) => r.continue({ url: r.request().url().replace("127.0.0.1", "host.docker.internal") }));
  const bytes = { js: 0, n: 0 };
  page.on("response", async (r) => {
    if (r.request().resourceType() === "script") {
      bytes.n++;
      bytes.js += (await r.body().catch(() => Buffer.alloc(0))).length;
    }
  });
  const t0 = Date.now();
  await page.goto(app.url);
  await page.locator(".day-cell").nth(100).waitFor();
  const firstCells = Date.now() - t0;
  await page.waitForLoadState("networkidle");
  const loaded = { ...bytes };

  await app.login(page);
  await page.locator(".source-badge", { hasText: "Supabase" }).waitFor();
  await page.waitForTimeout(300);

  // 保存の前に、見張りと目印を付ける
  await page.evaluate(() => {
    const cells = document.querySelectorAll(".day-cell");
    window.__d7 = cells[6];
    window.__d7.tabIndex = 0;
    window.__d7.focus();
    window.__m = { records: 0, added: 0, removed: 0, attributes: 0, text: 0 };
    const obs = new MutationObserver((list) => {
      for (const m of list) {
        window.__m.records++;
        window.__m.added += m.addedNodes.length;
        window.__m.removed += m.removedNodes.length;
        if (m.type === "attributes") window.__m.attributes++;
        if (m.type === "characterData") window.__m.text++;
      }
    });
    for (const sel of ["#grid", "#stats"]) {
      obs.observe(document.querySelector(sel), { subtree: true, childList: true, attributes: true, characterData: true });
    }
    window.__obs = obs;
  });
  const before = await page.evaluate(() => document.activeElement === window.__d7);

  // Day 5 を開いて、状態を変えて保存
  await page.locator(".day-cell").nth(4).click();
  const cur = await page.inputValue("#statusSelect");
  await page.selectOption("#statusSelect", cur === "done" ? "in_progress" : "done");
  await page.click("button:has-text('保存')");
  await page.waitForFunction(() => {
    const m = document.getElementById("editModal");
    return !m || m.classList.contains("hidden");
  });
  await page.waitForTimeout(300);

  const r = await page.evaluate(() => ({
    ...window.__m,
    d7Same: window.__d7.isConnected,
    focusKept: document.activeElement === window.__d7,
    activeTag: document.activeElement.tagName,
  }));

  // イベントリスナーの数（Chrome の DevTools の仕組みで数える）
  const cdp = await page.context().newCDPSession(page);
  async function listeners(expr) {
    const { result } = await cdp.send("Runtime.evaluate", { expression: expr });
    if (!result.objectId) return "-";
    const { listeners } = await cdp.send("DOMDebugger.getEventListeners", { objectId: result.objectId });
    return listeners.map((l) => l.type).join(",") || "なし";
  }
  const cellL = await listeners("document.querySelectorAll('.day-cell')[0]");
  const gridL = await listeners("document.getElementById('grid')");
  const rootL = await listeners("document.getElementById('root') ?? document.body");
  let cellsWith = 0;
  for (let i = 0; i < 101; i++) {
    const v = await listeners(`document.querySelectorAll('.day-cell')[${i}]`);
    if (v !== "なし") cellsWith++;
  }

  console.log(`== ${app.name}`);
  console.log(`  最初の101マスが出るまで ${firstCells}ms、読み込んだ JS ${loaded.n}本・${(loaded.js / 1024).toFixed(0)}KB（圧縮前）`);
  console.log(`  Day 5 の保存で #grid・#stats に起きた変化: ${r.records}回（要素の追加 ${r.added}・削除 ${r.removed}・属性 ${r.attributes}・文字 ${r.text}）`);
  console.log(`  隣の Day 7 の要素は同じまま: ${r.d7Same}`);
  console.log(`  Day 7 のフォーカス: 保存の前 ${before} → 後 ${r.focusKept}（後の activeElement: ${r.activeTag}）`);
  console.log(`  リスナー: マス1つ [${cellL}]、リスナーのあるマス ${cellsWith}/101、#grid [${gridL}]、ルート [${rootL.slice(0, 120)}…]`);
  await page.close();
}
await browser.close();
