// ステップ4: 対策の後に、ステップ2・3と同じ壊し方をもう一度。加えて、圏外で押して 10 秒後に戻す・開き直した時の下書き
import { BASE, MARKS, NET, STATE, launch, throttle } from "./lib.mjs";

const browser = await launch();
const t0 = Date.now();

async function count(c, body) {
  const q = await c.newPage();
  await q.goto(BASE + "/");
  const n = await q.locator(".post-body", { hasText: body }).count();
  await q.close();
  return n;
}
const look = (p) => p.evaluate(() => ({
  errorPage: !!document.querySelector("h1")?.textContent.includes("いま表示できません"),
  text: document.querySelector("textarea[name=body]")?.value ?? null,
  note: [...document.querySelectorAll(".card .error, .card [role=status]")].map((e) => e.textContent).join(" / "),
}));
async function hydrated(p) {
  await p.waitForFunction(() => { const b = [...document.querySelectorAll("button")].find((x) => x.textContent === "投稿する"); return b && Object.keys(b).some((k) => k.startsWith("__reactProps")); }, null, { timeout: 60_000 });
}

if (!process.env.ONLY_C) {
// (a) 遅い 3G で、hydration の前に 1・2・3 回押す
const a = [];
for (const presses of [1, 2, 3]) {
  const c = await browser.newContext({ storageState: STATE });
  const p = await c.newPage();
  await p.addInitScript(MARKS);
  await throttle(p, NET.slow3g);
  await p.goto(BASE + "/", { waitUntil: "commit" });
  await p.waitForSelector(".post");
  const body = `対策の後 ${presses} 回押した ${t0}`;
  await p.fill("textarea[name=body]", body);
  for (let i = 0; i < presses; i++) { await p.click('button:has-text("投稿する")', { noWaitAfter: true }); await p.waitForTimeout(300); }
  const early = await p.evaluate(() => !window.__marks.hydrated);
  await hydrated(p);
  await p.waitForTimeout(5000);
  a.push({ presses, beforeHydration: early, inDb: await count(c, body), ...(await look(p)) });
  await c.close();
}
console.log("(a) hydration の前に押す"); console.table(a);

// (b) Server Action の fetch を切る。first = 最初の 1 回だけ切る、all = 4 回（1 回目と送り直し 3 回）とも切って、その後に利用者が押す
const b = [];
for (const cut of ["A", "B"]) {
  for (const times of [1, 4]) {
    const c = await browser.newContext({ storageState: STATE });
    const p = await c.newPage();
    await p.goto(BASE + "/");
    await hydrated(p);
    const body = `対策の後 瞬断 ${cut}×${times} ${t0}`;
    let left = times;
    await p.route("**/*", async (route) => {
      const r = route.request();
      if (left <= 0 || r.method() !== "POST" || !r.headers()["next-action"]) return route.fallback();
      left--;
      if (cut === "A") return route.abort("internetdisconnected");
      await route.fetch();
      return route.abort("connectionreset");
    });
    await p.fill("textarea[name=body]", body);
    const t = Date.now();
    await p.click('button:has-text("投稿する")');
    const notes = new Set();
    // 落ち着くまで（ボタンが押せるに戻るまで）の知らせを拾う
    for (let i = 0; i < 150; i++) {
      const s = await look(p);
      if (s.note) notes.add(s.note.replace(/（\d\/3）/, "（n/3）"));
      if (i > 3 && (await p.locator('button:has-text("投稿する")').isEnabled())) break;
      await p.waitForTimeout(100);
    }
    const ms = Date.now() - t;
    const seen = await look(p);
    const db1 = await count(c, body);
    let db2 = "-";
    if (times === 4) { await p.click('button:has-text("投稿する")'); await p.waitForTimeout(2000); db2 = await count(c, body); }
    b.push({ cut, cutTimes: times, errorPage: seen.errorPage, text: seen.text === body ? "残る" : JSON.stringify(seen.text), settledMs: ms, notes: [...notes].join(" → ").slice(0, 90), db: db1, dbAfterPressAgain: db2 });
    await c.close();
  }
}
console.log("(b) 瞬断"); console.table(b);

}
// (c) 圏外で押し、10 秒後に戻す
{
  const c = await browser.newContext({ storageState: STATE });
  const p = await c.newPage();
  await p.goto(BASE + "/");
  await hydrated(p);
  const body = `対策の後 圏外 ${t0}`;
  await p.fill("textarea[name=body]", body);
  await c.setOffline(true);
  await p.waitForTimeout(200);
  const before = await look(p);
  await p.click('button:has-text("投稿する")');
  await p.waitForTimeout(10_000);
  const during = await look(p);
  await c.setOffline(false);
  const t = Date.now();
  await p.waitForSelector(`.post-body:has-text("${body}")`, { timeout: 30_000 });
  const ms = Date.now() - t;
  await p.waitForTimeout(500);
  console.log("(c) 圏外", JSON.stringify({ before: before.note, during, sentAfterOnlineMs: ms, after: await look(p), inDb: await count(c, body) }));
  await c.close();
}

// (d) 書きかけで開き直す（下書きが戻るか）
{
  const c = await browser.newContext({ storageState: STATE });
  const p = await c.newPage();
  await p.goto(BASE + "/");
  await hydrated(p);
  await p.fill("textarea[name=body]", "書きかけの下書き");
  const key1 = await p.inputValue("input[name=idempotencyKey]");
  await p.reload();
  await hydrated(p);
  await p.waitForTimeout(300);
  console.log("(d) 開き直し", JSON.stringify({ text: await p.inputValue("textarea[name=body]"), sameKey: key1 === (await p.inputValue("input[name=idempotencyKey]")) }));
  await p.fill("textarea[name=body]", "");
  await p.evaluate(() => localStorage.clear());
  await c.close();
}
await browser.close();
