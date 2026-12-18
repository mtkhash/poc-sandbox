// ステップ3: 投稿の Server Action の通信を切る。A = 送る前、B = BFF が Go に書かせて返事を受け取った後（ブラウザには届かない）
// 画面に何が出るか・文が残るか・DB の件数、そのあと利用者が送り直したら何件になるか
import { BASE, STATE, launch } from "./lib.mjs";

const browser = await launch();
const t0 = Date.now();
const rows = [];

async function count(c, body) {
  const q = await c.newPage();
  await q.goto(BASE + "/");
  const n = await q.locator(".post-body", { hasText: body }).count();
  await q.close();
  return n;
}

async function look(p) {
  return p.evaluate(() => ({
    errorPage: !!document.querySelector("h1")?.textContent.includes("いま表示できません"),
    text: document.querySelector("textarea[name=body]")?.value ?? null,
    button: (() => { const b = [...document.querySelectorAll("button")].find((x) => x.textContent === "投稿する"); return b ? (b.disabled ? "押せない" : "押せる") : "なし"; })(),
    message: [...document.querySelectorAll(".card .error")].map((e) => e.textContent).join(" / "),
  }));
}

for (const cut of ["A", "B"]) {
  for (let run = 0; run < 3; run++) {
    const c = await browser.newContext({ storageState: STATE });
    const p = await c.newPage();
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message.slice(0, 80)));
    p.on("console", (m) => m.type() === "error" && errors.push("console: " + m.text().slice(0, 80)));
    await p.goto(BASE + "/");
    await p.waitForFunction(() => { const b = [...document.querySelectorAll("button")].find((x) => x.textContent === "投稿する"); return b && Object.keys(b).some((k) => k.startsWith("__reactProps")); });
    const body = `瞬断 ${cut} の投稿 ${t0}-${run}`;
    let cutOnce = true;
    await p.route("**/*", async (route) => {
      const r = route.request();
      if (!cutOnce || r.method() !== "POST" || !r.headers()["next-action"]) return route.fallback();
      cutOnce = false;
      if (cut === "A") return route.abort("internetdisconnected");
      await route.fetch(); // BFF まで届け、Go が書く。返事はブラウザに渡さない
      return route.abort("connectionreset");
    });
    await p.fill("textarea[name=body]", body);
    await p.click('button:has-text("投稿する")');
    await p.waitForTimeout(3000);
    const seen = await look(p);
    const db1 = await count(c, body);
    // 利用者の送り直し: エラーの画面なら「もう一度」を押して書き直す、文が残っていればそのまま押す
    let retry;
    if (seen.errorPage) {
      await p.click('button:has-text("もう一度")');
      await p.waitForSelector("textarea[name=body]", { timeout: 10_000 }).catch(() => {});
      const left = await p.inputValue("textarea[name=body]").catch(() => null);
      retry = left === body ? "もう一度 → 文が残る" : "もう一度 → 書き直す";
      if (left !== body) await p.fill("textarea[name=body]", body);
    } else retry = "そのまま押す";
    await p.click('button:has-text("投稿する")', { timeout: 5000 }).catch((e) => (retry += "（押せない）"));
    await p.waitForTimeout(2000);
    rows.push({ cut, run, errorPage: seen.errorPage, textLeft: seen.text === body ? "残る" : seen.text === null ? "フォームなし" : JSON.stringify(seen.text), button: seen.button, message: seen.message, dbAfterCut: db1, retry, dbAfterRetry: await count(c, body), errors: [...new Set(errors)].join(" | ").slice(0, 120) });
    await c.close();
  }
}
console.table(rows.map(({ errors, ...r }) => r));
for (const r of rows.slice(0, 1).concat(rows.slice(3, 4))) console.log(r.cut, "errors:", r.errors);
await browser.close();
